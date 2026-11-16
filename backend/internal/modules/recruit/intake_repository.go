package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
)

// The SQL of resume intake and of the analysis queue. The queue is the candidates table: a row whose
// analysis_status is 'analyzing' is a job; a worker claims it by setting analysis_lease_until (FOR UPDATE SKIP
// LOCKED, so two workers never take the same one), renews the lease while it works, and writes the result back
// only if analysis_generation is still the one it claimed. Everything that starts an analysis anew (enqueue)
// adds 1 to the generation, so the result of a run that was overtaken (a new resume, a retry, a purge) is
// dropped instead of overwriting newer data. The worker runs as the system (datascope.AllAccess); the requests
// that read these rows for a person go through the owner scope like every other query on candidates.

const (
	// leaseDuration is how long a claim holds; a worker renews it while it works (leaseRenewEvery), so it only
	// runs out when the worker died.
	leaseDuration   = 7 * time.Minute
	leaseRenewEvery = time.Minute
	// maxAnalysisAttempts is how many times a candidate may be claimed since its last enqueue: a run that
	// crashes every time (a poison resume) stops after this many instead of blocking a worker for ever.
	maxAnalysisAttempts = 3
)

// failedAnalysisNote is the system note on a candidate whose analysis failed (rims' wording).
const failedAnalysisNote = "分析大师分析失败（评分/结构化为空），可在详情页手动重试"

// leaseSeconds is the lease as a SQL argument.
func leaseSeconds() float64 { return leaseDuration.Seconds() }

// ---------------------------------------------------------------- the analysis queue

// analysisJob is a candidate a worker has claimed.
type analysisJob struct {
	ID         int
	Generation int
	Attempts   int
}

// clearAnalysisSQL is the SET list of a failed analysis: the status, the code, and no analysis results at all,
// so that nothing computed earlier is shown as if it were current.
const failedAnalysisSet = `analysis_status = 'failed', analysis_error = $%d, analysis_lease_until = NULL, analysis_finished_at = now(),
	ai_match_score = 0, ai_parsed_info = '{}', ai_mandatory_check = '{}', skill_assessment = '[]', updated_at = now()`

// ClaimAnalysis takes the oldest candidate whose analysis is waiting (no lease, or an expired one) and leases it.
// nil when there is none.
func (r *Repository) ClaimAnalysis(ctx context.Context) (*analysisJob, error) {
	job := &analysisJob{}
	err := r.pool.QueryRow(ctx, `
		UPDATE candidates SET analysis_lease_until = now() + make_interval(secs => $1), analysis_attempts = analysis_attempts + 1
		WHERE id = (
			SELECT id FROM candidates
			WHERE analysis_status = 'analyzing' AND deleted_at IS NULL
			  AND (analysis_lease_until IS NULL OR analysis_lease_until < now())
			ORDER BY analysis_started_at NULLS FIRST, id
			LIMIT 1
			FOR UPDATE SKIP LOCKED)
		RETURNING id, analysis_generation, analysis_attempts`, leaseSeconds()).Scan(&job.ID, &job.Generation, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim analysis: %w", err)
	}
	return job, nil
}

// FailExhaustedAnalyses fails the candidates whose analysis was claimed maxAnalysisAttempts times without ever
// finishing (the lease ran out each time): their worker died on them. Each gets the system note.
func (r *Repository) FailExhaustedAnalyses(ctx context.Context) (int, error) {
	n := 0
	err := r.InTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE candidates SET `+fmt.Sprintf(failedAnalysisSet, 2)+`
			WHERE analysis_status = 'analyzing' AND deleted_at IS NULL AND analysis_attempts >= $1
			  AND (analysis_lease_until IS NULL OR analysis_lease_until < now())
			RETURNING id`, maxAnalysisAttempts, sseCodeAIFailed)
		if err != nil {
			return err
		}
		var ids []int
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: id, Type: EventNote, Content: failedAnalysisNote}); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

// RenewAnalysisLease extends the lease of a job that is still being worked on; false when the job is no longer
// the worker's (a new generation, deleted, finished).
func (r *Repository) RenewAnalysisLease(ctx context.Context, id, generation int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE candidates SET analysis_lease_until = now() + make_interval(secs => $3)
		WHERE id = $1 AND analysis_generation = $2 AND analysis_status = 'analyzing' AND deleted_at IS NULL`,
		id, generation, leaseSeconds())
	return tag.RowsAffected() == 1, err
}

// ReleaseAnalysis gives a job back (a worker that is shutting down): the lease is dropped and the claim does not
// count against the attempts, so the next worker takes it at once.
func (r *Repository) ReleaseAnalysis(ctx context.Context, id, generation int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE candidates SET analysis_lease_until = NULL, analysis_attempts = GREATEST(analysis_attempts - 1, 0)
		WHERE id = $1 AND analysis_generation = $2 AND analysis_status = 'analyzing'`, id, generation)
	return err
}

// analysisRow is what an analysis reads about a candidate.
type analysisRow struct {
	ID           int
	Name         string
	Phone        string
	Scope        Scope
	Status       AnalysisStatus
	Generation   int
	ResumeText   string
	HasStructure bool // work or project experience is there
	JobID        *int
	JobTitle     string
	JD           string
}

// scanAnalysisRow reads the columns of analysisColumns.
func scanAnalysisRow(row pgx.Row) (*analysisRow, error) {
	a := &analysisRow{}
	var work, projects []byte
	var jobTitle, jd *string
	err := row.Scan(&a.ID, &a.Name, &a.Phone, &a.Scope, &a.Status, &a.Generation, &a.ResumeText, &work, &projects, &a.JobID, &jobTitle, &jd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, err
	}
	a.HasStructure = jsonListLen(work) > 0 || jsonListLen(projects) > 0
	if jobTitle != nil {
		a.JobTitle = *jobTitle
	}
	if jd != nil {
		a.JD = *jd
	}
	return a, nil
}

const analysisColumns = `c.id, c.name, c.phone, c.candidate_scope, c.analysis_status, c.analysis_generation, c.resume_text, c.work_experience,
	c.project_experience, c.job_id, j.title, j.job_description`

func jsonListLen(raw []byte) int {
	var l []any
	if json.Unmarshal(raw, &l) != nil {
		return 0
	}
	return len(l)
}

// LoadForAnalysis reads a live candidate (within the request's owner scope; the worker's is the system's) with
// the vacancy it is matched against.
func (r *Repository) LoadForAnalysis(ctx context.Context, q Querier, id int) (*analysisRow, error) {
	var a sqlArgs
	w := where("c.id = "+a.Add(id), NotDeleted("c"), ownerCond(ctx, "c", &a))
	return scanAnalysisRow(q.QueryRow(ctx, "SELECT "+analysisColumns+` FROM candidates c LEFT JOIN job_vacancies j ON j.id = c.job_id`+w, a.vals...))
}

// LockForAnalysis is LoadForAnalysis taking the row FOR UPDATE.
func (r *Repository) LockForAnalysis(ctx context.Context, tx pgx.Tx, id int) (*analysisRow, error) {
	var a sqlArgs
	w := where("c.id = "+a.Add(id), NotDeleted("c"), ownerCond(ctx, "c", &a))
	return scanAnalysisRow(tx.QueryRow(ctx, "SELECT "+analysisColumns+` FROM candidates c LEFT JOIN job_vacancies j ON j.id = c.job_id`+w+" FOR UPDATE OF c", a.vals...))
}

// EnqueueAnalysis puts a candidate in the analysis queue: status 'analyzing', a new generation (so whatever
// older run is in flight is dropped), no lease, no attempts. Call it in the transaction of the change that
// makes the analysis necessary, then wake the worker after the commit.
func (r *Repository) EnqueueAnalysis(ctx context.Context, q Querier, id int) error {
	tag, err := q.Exec(ctx, `
		UPDATE candidates SET analysis_status = 'analyzing', analysis_started_at = now(), analysis_finished_at = NULL,
			analysis_lease_until = NULL, analysis_attempts = 0, analysis_generation = analysis_generation + 1,
			analysis_error = NULL, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("enqueue analysis: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrCandidateNotFound
	}
	return nil
}

// ClearAnalysis takes a candidate out of the analysis for good (a resume that was replaced while the candidate is
// in the talent pool, which has nothing to be matched against): status 'none', a new generation so that a run in
// flight is dropped.
func (r *Repository) ClearAnalysis(ctx context.Context, q Querier, id int) error {
	_, err := q.Exec(ctx, `
		UPDATE candidates SET analysis_status = 'none', analysis_started_at = NULL, analysis_finished_at = NULL,
			analysis_lease_until = NULL, analysis_attempts = 0, analysis_generation = analysis_generation + 1,
			analysis_error = NULL, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id)
	return err
}

// SaveStructure writes the work and project experience found by the recovery step of an analysis. It applies
// only to the generation the worker claimed.
func (r *Repository) SaveStructure(ctx context.Context, id, generation int, st Structure) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE candidates SET work_experience = $3, project_experience = $4, updated_at = now()
		WHERE id = $1 AND analysis_generation = $2 AND analysis_status = 'analyzing' AND deleted_at IS NULL`,
		id, generation, mustJSON(st.Work), mustJSON(st.Projects))
	return tag.RowsAffected() == 1, err
}

// SaveAnalysis writes an analysis as the candidate's current one and sets the status to done. It applies only
// when the candidate is live and still of the generation the caller started from; fromQueue says whether the
// caller is the worker (the status must still be 'analyzing') or a rescore (it must not be: an analysis in
// flight owns the results). false means the result was dropped.
func (r *Repository) SaveAnalysis(ctx context.Context, id, generation int, a *Analysis, fromQueue bool) (bool, error) {
	statusCond := "analysis_status = 'analyzing'"
	if !fromQueue {
		statusCond = "analysis_status <> 'analyzing'"
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE candidates SET ai_parsed_info = $3, ai_match_score = $4, skill_assessment = $5, ai_mandatory_check = $6,
			analysis_status = 'done', analysis_error = NULL, analysis_lease_until = NULL, analysis_finished_at = now(), updated_at = now()
		WHERE id = $1 AND analysis_generation = $2 AND deleted_at IS NULL AND `+statusCond,
		id, generation, mustJSON(a.Score), a.Score.TotalScore, mustJSON(a.Skills), mustJSON(a.Mandatory))
	return tag.RowsAffected() == 1, err
}

// FailAnalysis records that the analysis failed (see failedAnalysisSet) with the system note, when the
// candidate is still of that generation. false means it was dropped.
func (r *Repository) FailAnalysis(ctx context.Context, id, generation int, code string) (bool, error) {
	applied := false
	err := r.InTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE candidates SET `+fmt.Sprintf(failedAnalysisSet, 3)+`
			WHERE id = $1 AND analysis_generation = $2 AND analysis_status = 'analyzing' AND deleted_at IS NULL`, id, generation, code)
		if err != nil {
			return err
		}
		if applied = tag.RowsAffected() == 1; !applied {
			return nil
		}
		return r.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: id, Type: EventNote, Content: failedAnalysisNote})
	})
	return applied, err
}

// SaveStructureOnly is parse-structure's write: the work and project experience, nothing else, when the
// candidate is live and still of the generation it was read at.
func (r *Repository) SaveStructureOnly(ctx context.Context, id, generation int, st Structure) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE candidates SET work_experience = $3, project_experience = $4, updated_at = now()
		WHERE id = $1 AND analysis_generation = $2 AND deleted_at IS NULL`, id, generation, mustJSON(st.Work), mustJSON(st.Projects))
	return tag.RowsAffected() == 1, err
}

// ---------------------------------------------------------------- phone and archive lookups

// IntakeHolder is the live candidate that holds a phone number, seen through the requester's owner scope:
// InScope false means the requester may not learn anything about it.
type IntakeHolder struct {
	ID            int
	Name          string
	Scope         Scope
	ReserveReason *string
	ReservedAt    *time.Time
	InScope       bool
}

// FindIntakeHolder looks for a live candidate with the phone number other than exceptID. It sees every owner
// (the unique index does) and says whether the requester may see the holder.
func (r *Repository) FindIntakeHolder(ctx context.Context, q Querier, phone string, exceptID int) (*IntakeHolder, error) {
	var a sqlArgs
	visible := ownerCond(ctx, "c", &a)
	if visible == "" {
		visible = "TRUE"
	}
	h := &IntakeHolder{}
	err := q.QueryRow(ctx, `
		SELECT c.id, c.name, c.candidate_scope, c.reserve_reason, c.reserved_at, (`+visible+`)
		FROM candidates c WHERE c.phone = `+a.Add(phone)+` AND c.id <> `+a.Add(exceptID)+` AND c.deleted_at IS NULL ORDER BY c.id LIMIT 1`, a.vals...).
		Scan(&h.ID, &h.Name, &h.Scope, &h.ReserveReason, &h.ReservedAt, &h.InScope)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return h, err
}

// TrashDuplicate is a deleted candidate with the same phone number, offered to the uploader (keep the new
// record or go back to the old one).
type TrashDuplicate struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	DeletedAt     *time.Time `json:"deleted_at"`
	CurrentStatus Status     `json:"current_status"`
}

// FindTrashDuplicate is the newest deleted candidate with the phone number, within the requester's owner scope
// (a recycle bin entry of somebody else's is not theirs to know about); nil when there is none.
func (r *Repository) FindTrashDuplicate(ctx context.Context, q Querier, phone string, exceptID int) (*TrashDuplicate, error) {
	if IsPlaceholderPhone(phone) || phone == "" {
		return nil, nil
	}
	var a sqlArgs
	w := where("c.phone = "+a.Add(phone), "c.deleted_at IS NOT NULL", "c.id <> "+a.Add(exceptID), ownerCond(ctx, "c", &a))
	t := &TrashDuplicate{}
	err := q.QueryRow(ctx, `SELECT c.id, c.name, c.phone, c.deleted_at, c.current_status FROM candidates c`+w+` ORDER BY c.deleted_at DESC, c.id DESC LIMIT 1`, a.vals...).
		Scan(&t.ID, &t.Name, &t.Phone, &t.DeletedAt, &t.CurrentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

// ArchiveRecord is one row of the historical resume library (resume_archive) for a phone number.
type ArchiveRecord struct {
	ID          int             `json:"id"`
	SourceSheet *string         `json:"source_sheet"`
	Name        *string         `json:"name"`
	Data        json.RawMessage `json:"data"` // only the columns the record's batch makes public
	CreatedAt   time.Time       `json:"created_at"`
	// HiddenFieldCount is how many columns of the record are left out of Data
	HiddenFieldCount int `json:"hidden_field_count"`
}

// archiveDateKeys are the fields of an archive row's data that carry its date, newest first among the records of one
// batch (rims sorts by them as text); only a date that the batch makes public is looked at.
var archiveDateKeys = []string{"面试日期", "日期"}

// ArchiveSheetField is the pseudo column that makes the sheet a record came from (free text of the old system) part
// of a hint. It is a public column like a header, off unless the batch opens it.
const ArchiveSheetField = "来源表"

// FindArchiveHits lists the historical records of a phone number, the newest batch first (then by the date of the
// record when the batch makes it public, then newest id first): never by a column that is hidden. The number is normalised like
// the archive's phone_norm; anything that is not a mainland mobile number has no history.
//
// Deliberately NOT limited by the owner scope (no ownerCond): every uploader is told that a number has a history
// whoever imported it, which is the point of a duplicate check. What an uploader is told of the record is another
// matter: the rows come from an old system and may hold sensitive notes, so each record is cut down to the
// columns its batch makes public (public_fields; none unless the importer opened them) before it leaves this
// function, and the batches whose retention is over are not looked at. The callers (the upload streams, the batch
// import) never get more than that; the whole record is for the people who may browse the library
// (ListArchive, recruit:archive-view).
func (r *Repository) FindArchiveHits(ctx context.Context, q Querier, phone string) ([]ArchiveRecord, error) {
	norm := NormalizePhone(phone)
	if !isMobile(norm) {
		return []ArchiveRecord{}, nil
	}
	rows, err := q.Query(ctx, `
		SELECT a.id, a.source_sheet, a.name, a.data, a.created_at, b.public_fields, b.imported_at
		FROM resume_archive a JOIN resume_archive_batches b ON b.id = a.import_batch
		WHERE a.phone_norm = $1 AND `+notExpired("b"), norm)
	if err != nil {
		return nil, fmt.Errorf("find archive hits: %w", err)
	}
	defer rows.Close()
	type hit struct {
		rec        ArchiveRecord
		public     []string
		importedAt time.Time
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.rec.ID, &h.rec.SourceSheet, &h.rec.Name, &h.rec.Data, &h.rec.CreatedAt, &h.public, &h.importedAt); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range hits {
		h := &hits[i]
		h.rec.Data, h.rec.HiddenFieldCount = pickPublic(h.rec.Data, h.public)
		if !slices.Contains(h.public, ArchiveSheetField) {
			h.rec.SourceSheet = nil
		}
	}
	date := func(data json.RawMessage) string {
		var d map[string]any
		if json.Unmarshal(data, &d) != nil {
			return ""
		}
		for _, k := range archiveDateKeys {
			if s := jsonText(d[k]); s != "" {
				return s
			}
		}
		return ""
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if !hits[i].importedAt.Equal(hits[j].importedAt) {
			return hits[i].importedAt.After(hits[j].importedAt)
		}
		if di, dj := date(hits[i].rec.Data), date(hits[j].rec.Data); di != dj {
			return di > dj
		}
		return hits[i].rec.ID > hits[j].rec.ID
	})
	out := make([]ArchiveRecord, len(hits))
	for i, h := range hits {
		out[i] = h.rec
	}
	return out, nil
}

func isMobile(phone string) bool {
	if len(phone) != 11 || phone[0] != '1' || phone[1] < '3' || phone[1] > '9' {
		return false
	}
	return strings.Trim(phone, "0123456789") == ""
}

// ---------------------------------------------------------------- inserting an intake candidate

// NewIntakeCandidate is a candidate made from an uploaded resume.
type NewIntakeCandidate struct {
	Name           string
	Phone          string
	Email          *string
	BaseCity       string
	JobID          *int
	Source         string
	ExpectedSalary string
	Years, Age     *int
	ResumeText     string
	FileKey        string
	FileName       string
	FileSize       int64
	Education      Education
	Structure      Structure
	CreatedBy      string

	// ToPool puts it in the talent pool (no vacancy), with the reserve fields.
	ToPool                          bool
	ReserveReason, ReserveDirection *string

	// Analysis is the state it starts in: 'analyzing' (a worker will do it), 'none' (nothing to analyse, the
	// pool), or 'done' / 'failed' with the result already known (a batch file, analysed inline).
	Analysis      AnalysisStatus
	AnalysisError string
	Result        *Analysis
}

// cityOfIntake turns the city text a resume read into the pair of columns a candidate stores: the text stays when it
// names no district (未知 included), and the dictionary code replaces it when it does. An empty text means neither.
func (r *Repository) cityOfIntake(ctx context.Context, q Querier, text string) (baseCity, code *string, err error) {
	if text == "" {
		return nil, nil, nil
	}
	code, err = r.matchDistrict(ctx, q, text)
	if err != nil {
		return nil, nil, err
	}
	if code != nil {
		return nil, code, nil
	}
	return &text, nil, nil
}

// InsertIntakeCandidate inserts the candidate; errPhoneUnique when a live candidate holds the phone number.
//
// The city a resume read is matched to the dictionary here, at the write: a text that names a district stores the
// code and leaves the text channel empty (the two are exclusive), a text that names none keeps its text (未知, an
// overseas city, an alias) -- a resume or a spreadsheet cell that reads a city this data does not carry is not a
// reason to fail the row. The preview the uploader sees is written before this and still shows the text as read.
func (r *Repository) InsertIntakeCandidate(ctx context.Context, q Querier, n NewIntakeCandidate) (int, error) {
	parsed, mandatory, skills, score := []byte(`{}`), []byte(`{}`), []byte(`[]`), 0
	if n.Result != nil {
		parsed, mandatory, skills, score = mustJSON(n.Result.Score), mustJSON(n.Result.Mandatory), mustJSON(n.Result.Skills), n.Result.Score.TotalScore
	}
	baseCity, code, err := r.cityOfIntake(ctx, q, n.BaseCity)
	if err != nil {
		return 0, err
	}
	var id int
	err = q.QueryRow(ctx, `
		INSERT INTO candidates (name, phone, email, base_city, district_code, job_id, source, expected_salary, years_of_experience, age,
			resume_text, resume_file_key, resume_file_name, resume_file_size, education, work_experience, project_experience,
			ai_parsed_info, ai_match_score, skill_assessment, ai_mandatory_check,
			analysis_status, analysis_error, analysis_started_at, analysis_finished_at, analysis_generation,
			candidate_scope, reserve_reason, reserve_direction, reserved_at, reserved_by_user_id, created_by_user_id)
		VALUES ($1,$2,$3,$4,$27,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,
			$21::varchar, $22, CASE WHEN $21 = 'analyzing' THEN now() END, CASE WHEN $21 IN ('done','failed') THEN now() END,
			CASE WHEN $21 = 'analyzing' THEN 1 ELSE 0 END,
			CASE WHEN $23 THEN 'pool' ELSE 'pipeline' END, $24, $25, CASE WHEN $23 THEN now() END, CASE WHEN $23 THEN $26::varchar END, $26)
		RETURNING id`,
		n.Name, n.Phone, n.Email, baseCity, n.JobID, n.Source, n.ExpectedSalary, n.Years, n.Age,
		n.ResumeText, nullable(n.FileKey), nullable(n.FileName), nullableSize(n.FileKey, n.FileSize),
		mustJSON(n.Education), mustJSON(n.Structure.Work), mustJSON(n.Structure.Projects),
		parsed, score, skills, mandatory,
		string(n.Analysis), nullable(n.AnalysisError),
		n.ToPool, n.ReserveReason, n.ReserveDirection, n.CreatedBy, code).Scan(&id)
	if isUniqueViolation(err, constraintActivePhone) {
		return 0, errPhoneUnique
	}
	if e := candidateDistrictError(err); e != nil {
		return 0, e
	}
	if err != nil {
		return 0, fmt.Errorf("insert intake candidate: %w", err)
	}
	return id, nil
}

func nullableSize(key string, size int64) any {
	if key == "" {
		return nil
	}
	return size
}

// ---------------------------------------------------------------- a re-uploaded resume

// ReplacedResume is what a candidate's resume file was before a re-upload.
type ReplacedResume struct{ OldFileKey string }

// ReuploadFields are what a re-uploaded resume changes on a candidate. A text field that is empty leaves the
// stored value alone (rims: the new resume does not wipe what it did not say).
type ReuploadFields struct {
	Name           string
	Phone          string
	Email          string
	BaseCity       string
	ExpectedSalary string
	Years, Age     int
	ResumeText     string
	FileKey        string
	FileName       string
	FileSize       int64
	Education      Education
	Structure      Structure
}

// ApplyReupload replaces a candidate's resume and everything read from it, and clears the analysis results (the
// caller then enqueues a new analysis, or not). It returns the key of the file that was replaced.
func (r *Repository) ApplyReupload(ctx context.Context, tx pgx.Tx, id int, f ReuploadFields) (*ReplacedResume, error) {
	var old *string
	var oldCity, oldCode *string
	if err := tx.QueryRow(ctx, `SELECT resume_file_key, base_city, district_code FROM candidates WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&old, &oldCity, &oldCode); err != nil {
		return nil, fmt.Errorf("read old resume: %w", err)
	}
	// A re-uploaded resume that reads a city replaces the 城市 of the candidate: the dictionary code when the text
	// names one (the two channels are exclusive), the text when it does not. A resume that reads none leaves it alone.
	baseCity, code := oldCity, oldCode
	if f.BaseCity != "" {
		var err error
		if baseCity, code, err = r.cityOfIntake(ctx, tx, f.BaseCity); err != nil {
			return nil, err
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE candidates SET
			name = COALESCE($2, name), phone = COALESCE($3, phone), email = COALESCE($4, email),
			base_city = $5, district_code = $6, expected_salary = COALESCE($7, expected_salary),
			years_of_experience = COALESCE($8, years_of_experience), age = COALESCE($9, age),
			resume_text = $10, resume_file_key = $11, resume_file_name = $12, resume_file_size = $13,
			education = $14, work_experience = $15, project_experience = $16,
			ai_parsed_info = '{}', ai_match_score = 0, skill_assessment = '[]', ai_mandatory_check = '{}',
			updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`,
		id, nullable(f.Name), nullable(f.Phone), nullable(f.Email), baseCity, code, nullable(f.ExpectedSalary),
		zeroAsNil(f.Years), zeroAsNil(f.Age), f.ResumeText, f.FileKey, nullable(f.FileName), f.FileSize,
		mustJSON(f.Education), mustJSON(f.Structure.Work), mustJSON(f.Structure.Projects))
	if isUniqueViolation(err, constraintActivePhone) {
		return nil, errPhoneUnique
	}
	if e := candidateDistrictError(err); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, fmt.Errorf("apply reupload: %w", err)
	}
	rep := &ReplacedResume{}
	if old != nil {
		rep.OldFileKey = *old
	}
	return rep, nil
}

func zeroAsNil(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// ---------------------------------------------------------------- the resume file

// ResumeFile is where a candidate's resume lives.
type ResumeFile struct {
	Key  string
	Name string
}

// GetResumeFile reads the stored file of a live candidate within the request's owner scope.
func (r *Repository) GetResumeFile(ctx context.Context, id int) (*ResumeFile, error) {
	var a sqlArgs
	w := where("c.id = "+a.Add(id), NotDeleted("c"), ownerCond(ctx, "c", &a))
	var key, name *string
	err := r.pool.QueryRow(ctx, `SELECT c.resume_file_key, c.resume_file_name FROM candidates c`+w, a.vals...).Scan(&key, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read resume file: %w", err)
	}
	if key == nil || *key == "" {
		return nil, ErrResumeFileNotFound
	}
	f := &ResumeFile{Key: *key}
	if name != nil {
		f.Name = *name
	}
	return f, nil
}

// operatorContext is the context for a task the system carries out for somebody: their owner scope (so it only
// names what they may see), not the system's.
func operatorContext(ctx context.Context, owner datascope.Owner) context.Context {
	return datascope.WithOwner(ctx, owner)
}
