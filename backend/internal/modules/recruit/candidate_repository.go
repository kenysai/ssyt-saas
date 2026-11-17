package recruit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository holds the recruitment SQL. Candidate-related queries all apply the request's owner scope
// (ownerCond) except the ones that say otherwise next to them.
type Repository struct{ pool *pgxpool.Pool }

// NewRepository creates the repository.
func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// Querier is what both *pgxpool.Pool and pgx.Tx offer; repository methods take it so that a state change and
// its timeline event can share one transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// InTx runs fn in a transaction: committed when fn returns nil, rolled back otherwise.
func (r *Repository) InTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const (
	constraintActivePhone = "uq_candidates_active_phone"
	constraintTeamName    = "uq_recruit_project_teams_name"
)

// isUniqueViolation reports a unique violation of the named constraint.
func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// isForeignKeyViolation reports a foreign key violation (a RESTRICT that stopped a delete).
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// errPhoneUnique is internal: a write hit uq_candidates_active_phone. The service looks up who holds the
// number and turns it into a PhoneTakenError.
var errPhoneUnique = errors.New("phone already held by a live candidate")

// ---------------------------------------------------------------- reading candidates

const candidateFrom = `
	FROM candidates c
	LEFT JOIN job_vacancies j ON j.id = c.job_id
	LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id
	LEFT JOIN users cu ON cu.id = c.created_by_user_id
	LEFT JOIN users ru ON ru.id = c.rejected_by_user_id
	LEFT JOIN users su ON su.id = c.reserved_by_user_id
	LEFT JOIN LATERAL (
		SELECT w.total_score, w.ai_recommendation FROM written_exams w
		WHERE w.candidate_id = c.id AND w.status = 'graded'
		ORDER BY w.total_score DESC, w.graded_at DESC NULLS LAST, w.id DESC LIMIT 1
	) ex ON true`

// activeDuplicate is the SQL condition "a live candidate that the request may see holds this candidate's real
// phone number". A holder outside the owner scope does not count: it would tell who else's candidates exist.
func activeDuplicate(ctx context.Context, a *sqlArgs) string {
	cond := `c.phone <> '` + PlaceholderPhone + `' AND EXISTS (
		SELECT 1 FROM candidates dup WHERE dup.phone = c.phone AND dup.id <> c.id AND dup.deleted_at IS NULL`
	if o := ownerCond(ctx, "dup", a); o != "" {
		cond += " AND " + o
	}
	return cond + ")"
}

// listColumns are the columns of CandidateListItem, in scan order. The first %s is the ai_parsed_info
// expression (the column, or NULL for the light list), the second the activeDuplicate condition.
const listColumns = `
	c.id, c.name, c.phone, c.email, c.current_status, COALESCE(c.base_city, ''), c.district_code, c.job_id, j.title, j.project_team_id, t.name,
	c.ai_match_score, %s, c.age, c.expected_salary, c.years_of_experience, c.source, c.education,
	c.analysis_status, c.ai_mandatory_check,
	(SELECT count(*) FROM interviews i WHERE i.candidate_id = c.id),
	c.created_at, c.deleted_at,
	c.rejection_reason, c.rejection_note, c.rejected_at, c.rejected_by_user_id, ru.name,
	c.created_by_user_id, cu.name,
	c.candidate_scope, c.reserve_reason, c.reserve_direction, c.reserve_tags, c.reserve_note, c.reserved_at,
	c.reserved_by_user_id, su.name,
	(c.deleted_at IS NOT NULL AND %s),
	c.analysis_started_at, c.analysis_error, c.resume_file_name, (c.resume_file_key IS NOT NULL),
	ex.total_score, ex.ai_recommendation`

func listColumnsSQL(ctx context.Context, a *sqlArgs, light bool) string {
	parsed := "c.ai_parsed_info"
	if light {
		parsed = "NULL::jsonb"
	}
	return fmt.Sprintf(listColumns, parsed, activeDuplicate(ctx, a))
}

func scanTargets(it *CandidateListItem) []any {
	return []any{
		&it.ID, &it.Name, &it.Phone, &it.Email, &it.CurrentStatus, &it.BaseCity, &it.DistrictCode, &it.JobID, &it.JobTitle,
		&it.ProjectTeamID, &it.ProjectTeamName,
		&it.AIMatchScore, &it.AIParsedInfo, &it.Age, &it.ExpectedSalary, &it.YearsOfExperience, &it.Source, &it.Education,
		&it.AnalysisStatus, &it.AIMandatoryCheck,
		&it.InterviewCount,
		&it.CreatedAt, &it.DeletedAt,
		&it.RejectionReason, &it.RejectionNote, &it.RejectedAt, &it.RejectedByUserID, &it.RejectedByName,
		&it.CreatedByUserID, &it.CreatedByName,
		&it.CandidateScope, &it.ReserveReason, &it.ReserveDirection, &it.ReserveTags, &it.ReserveNote, &it.ReservedAt,
		&it.ReservedByUserID, &it.ReservedByName,
		&it.HasActiveDuplicate,
		&it.AnalysisStartedAt, &it.AnalysisError, &it.ResumeFileName, &it.HasResumeFile,
		&it.ExamScore, &it.ExamRecommendation,
	}
}

var sortOrders = map[string]string{
	"created_desc": "c.created_at DESC, c.id DESC",
	"created_asc":  "c.created_at ASC, c.id ASC",
	"score_high":   "c.ai_match_score DESC, c.updated_at DESC, c.id DESC",
	"score_low":    "c.ai_match_score ASC, c.updated_at DESC, c.id DESC",
	// the talent pool page: by when the person was put there ("saved N days"), not by when the record was made
	"reserved_desc": "c.reserved_at DESC, c.id DESC",
	"reserved_asc":  "c.reserved_at ASC, c.id ASC",
	// the best graded written exam; candidates without one come last either way
	"exam_high": "ex.total_score DESC NULLS LAST, c.updated_at DESC, c.id DESC",
	"exam_low":  "ex.total_score ASC NULLS LAST, c.updated_at DESC, c.id DESC",
}

// ExamRecNone is the exam_rec filter value for "no graded written exam".
const ExamRecNone = "none"

// gradedExam is the SQL condition "the candidate has a graded written exam", with the given recommendation
// when rec is not empty.
func gradedExam(rec string, a *sqlArgs) string {
	cond := `EXISTS (SELECT 1 FROM written_exams x WHERE x.candidate_id = c.id AND x.status = 'graded'`
	if rec != "" {
		cond += " AND x.ai_recommendation = " + a.Add(rec)
	}
	return cond + ")"
}

// ListCandidates is the candidate list: live candidates only, within the request's owner scope.
func (r *Repository) ListCandidates(ctx context.Context, f *CandidateFilter) (*Page[CandidateListItem], error) {
	var a sqlArgs
	conds := []string{NotDeleted("c"), ownerCond(ctx, "c", &a)}
	switch f.Scope {
	case string(ScopePool):
		conds = append(conds, "c.candidate_scope = "+a.Add(string(ScopePool)))
	case ScopeAll:
	default:
		conds = append(conds, PipelineOnly("c"))
	}
	if len(f.StatusIn) > 0 {
		vals := make([]string, len(f.StatusIn))
		for i, s := range f.StatusIn {
			vals[i] = string(s)
		}
		conds = append(conds, "c.current_status = ANY("+a.Add(vals)+")")
	} else if f.Status != "" {
		conds = append(conds, "c.current_status = "+a.Add(f.Status))
	}
	if f.JobID > 0 {
		conds = append(conds, "c.job_id = "+a.Add(f.JobID))
	}
	if f.JobTitle != "" {
		conds = append(conds, "j.title ILIKE "+a.Add(likePattern(f.JobTitle)))
	}
	if f.BaseCity != "" {
		conds = append(conds, "c.base_city = "+a.Add(f.BaseCity))
	}
	// A code answers for itself and, when it is a province, for every city under it: that is what storing the code
	// buys over the text. The text keeps matching texts only, so the two channels never answer for each other.
	if code := strings.TrimSpace(f.DistrictCode); code != "" {
		p := a.Add(code)
		conds = append(conds, "(c.district_code = "+p+" OR c.district_code IN (SELECT d.code FROM districts d WHERE d.parent_code = "+p+"))")
	}
	if f.ProjectTeamID > 0 {
		conds = append(conds, "j.project_team_id = "+a.Add(f.ProjectTeamID))
	}
	if f.Keyword != "" {
		p := a.Add(likePattern(f.Keyword))
		kw := "c.name ILIKE " + p + " OR c.phone ILIKE " + p
		if f.Scope == string(ScopePool) {
			// searching the pool is by what people did, so the resume text is searched there (and only there)
			kw += " OR c.resume_text ILIKE " + p
		}
		conds = append(conds, "("+kw+")")
	}
	if len(f.CreatorIDs) > 0 {
		conds = append(conds, "c.created_by_user_id = ANY("+a.Add(f.CreatorIDs)+")")
	}
	if f.Direction != "" {
		conds = append(conds, "c.reserve_direction = "+a.Add(f.Direction))
	}
	if f.Tag != "" {
		conds = append(conds, "c.reserve_tags @> to_jsonb("+a.Add(f.Tag)+"::text)")
	}
	if f.ReserveReason != "" {
		conds = append(conds, "c.reserve_reason = "+a.Add(f.ReserveReason))
	}
	if f.Degree != "" {
		conds = append(conds, "c.education->>'highest_degree' = "+a.Add(f.Degree))
	}
	if f.YearsMin != nil {
		conds = append(conds, "c.years_of_experience >= "+a.Add(*f.YearsMin))
	}
	if f.YearsMax != nil {
		conds = append(conds, "c.years_of_experience <= "+a.Add(*f.YearsMax))
	}
	if f.OfferStatus != "" {
		conds = append(conds, "EXISTS (SELECT 1 FROM offers o WHERE o.candidate_id = c.id AND o.status = "+a.Add(f.OfferStatus)+")")
	}
	switch f.ExamRec {
	case "":
	case ExamRecNone:
		conds = append(conds, "NOT "+gradedExam("", nil))
	default:
		conds = append(conds, gradedExam(f.ExamRec, &a))
	}
	w := where(conds...)

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) "+candidateFrom+w, a.vals...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count candidates: %w", err)
	}
	order, ok := sortOrders[f.Sort]
	if !ok {
		order = sortOrders["created_desc"]
	}
	limit, offset := a.Add(f.PageSize), a.Add((f.Page-1)*f.PageSize)
	cols := listColumnsSQL(ctx, &a, f.Light) // binds an argument: build it before a.vals is read
	items, err := r.queryList(ctx, "SELECT "+cols+candidateFrom+w+" ORDER BY "+order+" LIMIT "+limit+" OFFSET "+offset, a.vals)
	if err != nil {
		return nil, err
	}
	return &Page[CandidateListItem]{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

func (r *Repository) queryList(ctx context.Context, sql string, args []any) ([]CandidateListItem, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list candidates: %w", err)
	}
	defer rows.Close()
	items := []CandidateListItem{}
	for rows.Next() {
		var it CandidateListItem
		if err := rows.Scan(scanTargets(&it)...); err != nil {
			return nil, fmt.Errorf("scan candidate: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ptrs := make([]*CandidateListItem, len(items))
	for i := range items {
		ptrs[i] = &items[i]
	}
	if err := r.loadCandidateDistricts(ctx, ptrs...); err != nil {
		return nil, err
	}
	return items, nil
}

// loadCandidateDistricts fills DistrictName and DistrictNameEn on the given rows with one query, through the
// district package, so every screen words a stored code the same way ("浙江 / 杭州" for a city, "香港" for a
// province, and "Zhejiang / Hangzhou" / "Hong Kong" in English). A row without a code is left alone.
func (r *Repository) loadCandidateDistricts(ctx context.Context, items ...*CandidateListItem) error {
	codes := make([]string, 0, len(items))
	for _, it := range items {
		if it.DistrictCode != nil {
			codes = append(codes, *it.DistrictCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	names, err := district.NamesOf(ctx, r.pool, codes)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.DistrictCode == nil {
			continue
		}
		if name, ok := names[*it.DistrictCode]; ok {
			zh := name.Zh
			it.DistrictName = &zh
			it.DistrictNameEn = name.En
		}
	}
	return nil
}

// The direct candidate columns the recycle bin may sort by. The job title comes from a join and the
// status is free text, so neither is offered.
var trashSortFields = map[string]string{
	"name":           "c.name",
	"ai_match_score": "c.ai_match_score",
	"deleted_at":     "c.deleted_at",
}

const trashDefaultOrder = "c.deleted_at DESC, c.id DESC"

// ListTrash is the recycle bin: deleted candidates within the request's owner scope, newest deletion first.
func (r *Repository) ListTrash(ctx context.Context, f *TrashFilter) (*Page[CandidateListItem], error) {
	var a sqlArgs
	conds := []string{"c.deleted_at IS NOT NULL", ownerCond(ctx, "c", &a)}
	if f.Keyword != "" {
		p := a.Add(likePattern(f.Keyword))
		conds = append(conds, "(c.name ILIKE "+p+" OR c.phone ILIKE "+p+")")
	}
	if f.DupOnly {
		conds = append(conds, activeDuplicate(ctx, &a))
	}
	w := where(conds...)
	orderBy, err := sorting.OrderBy(f.Sort, f.Order, trashSortFields, trashDefaultOrder, "c.id")
	if err != nil {
		return nil, err
	}
	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) "+candidateFrom+w, a.vals...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count trash: %w", err)
	}
	limit, offset := a.Add(f.PageSize), a.Add((f.Page-1)*f.PageSize)
	cols := listColumnsSQL(ctx, &a, false) // binds an argument: build it before a.vals is read
	items, err := r.queryList(ctx, "SELECT "+cols+candidateFrom+w+" ORDER BY "+orderBy+" LIMIT "+limit+" OFFSET "+offset, a.vals)
	if err != nil {
		return nil, err
	}
	return &Page[CandidateListItem]{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// CreatorOptions lists, once each, the users who entered the candidates the request may see (live ones).
func (r *Repository) CreatorOptions(ctx context.Context) ([]CreatorOption, error) {
	var a sqlArgs
	w := where(NotDeleted("c"), "c.created_by_user_id IS NOT NULL", ownerCond(ctx, "c", &a))
	rows, err := r.pool.Query(ctx, `
		SELECT c.created_by_user_id, COALESCE(MIN(u.name), c.created_by_user_id)
		FROM candidates c LEFT JOIN users u ON u.id = c.created_by_user_id`+w+`
		GROUP BY c.created_by_user_id ORDER BY 2, 1`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list creators: %w", err)
	}
	defer rows.Close()
	out := []CreatorOption{}
	for rows.Next() {
		var o CreatorOption
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

const detailColumns = `, c.resume_text, c.work_experience, c.project_experience, c.skill_assessment,
	c.interview_question_bank, c.stability_assessment, c.stability_qa, t.stability_template,
	j.salary_min, j.salary_max, j.job_description, c.updated_at`

// GetCandidate reads one live candidate within the request's owner scope; ErrCandidateNotFound when it does
// not exist, is in the recycle bin, or is out of scope (the three look the same on purpose).
func (r *Repository) GetCandidate(ctx context.Context, q Querier, id int) (*CandidateDetail, error) {
	var a sqlArgs
	idp := a.Add(id)
	w := where("c.id = "+idp, NotDeleted("c"), ownerCond(ctx, "c", &a))
	d := &CandidateDetail{}
	var template []byte
	targets := append(scanTargets(&d.CandidateListItem), &d.ResumeText, &d.WorkExperience, &d.ProjectExperience,
		&d.SkillAssessment, &d.InterviewQuestions, &d.StabilityAssessment, &d.StabilityQA, &template,
		&d.JobSalaryMin, &d.JobSalaryMax, &d.JobDescription, &d.UpdatedAt)
	cols := listColumnsSQL(ctx, &a, false) // binds an argument: build it before a.vals is read
	err := q.QueryRow(ctx, "SELECT "+cols+detailColumns+candidateFrom+w, a.vals...).Scan(targets...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get candidate: %w", err)
	}
	d.ProjectTeamStabilityTemplate = decodeStringList(template)
	if err := r.loadCandidateDistricts(ctx, &d.CandidateListItem); err != nil {
		return nil, err
	}
	return d, nil
}

// ---------------------------------------------------------------- locking a candidate for a write

// rowState says which candidates a lock may take.
type rowState int

const (
	stateLive rowState = iota // not in the recycle bin
	stateAny                  // live or deleted: for operations that answer "wrong state" with a 400
)

// candidateRow is what a state change needs to know about a candidate.
type candidateRow struct {
	ID                  int
	Name, Phone         string
	Email               *string
	Status              Status
	Scope               Scope
	BaseCity            string
	DistrictCode        *string
	JobID               *int
	JobTitle            string
	TeamName            string
	Age, Years          *int
	ExpectedSalary      string
	Source              string
	StabilityAssessment string
	DeletedAt           *time.Time
}

// LockCandidate takes a candidate FOR UPDATE inside tx, within the request's owner scope. Not found, deleted
// (for stateLive) and out of scope all answer ErrCandidateNotFound.
func (r *Repository) LockCandidate(ctx context.Context, tx pgx.Tx, id int, st rowState) (*candidateRow, error) {
	var a sqlArgs
	conds := []string{"c.id = " + a.Add(id), ownerCond(ctx, "c", &a)}
	if st == stateLive {
		conds = append(conds, NotDeleted("c"))
	}
	row := &candidateRow{}
	err := tx.QueryRow(ctx, `
		SELECT c.id, c.name, c.phone, c.email, c.current_status, c.candidate_scope, COALESCE(c.base_city, ''), c.district_code, c.job_id,
		       COALESCE(j.title, ''), COALESCE(t.name, ''), c.age, c.years_of_experience, c.expected_salary,
		       c.source, c.stability_assessment, c.deleted_at
		FROM candidates c
		LEFT JOIN job_vacancies j ON j.id = c.job_id
		LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id`+where(conds...)+` FOR UPDATE OF c`, a.vals...).
		Scan(&row.ID, &row.Name, &row.Phone, &row.Email, &row.Status, &row.Scope, &row.BaseCity, &row.DistrictCode, &row.JobID,
			&row.JobTitle, &row.TeamName, &row.Age, &row.Years, &row.ExpectedSalary,
			&row.Source, &row.StabilityAssessment, &row.DeletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock candidate: %w", err)
	}
	return row, nil
}

// requireVisible checks that a candidate, live or in the recycle bin, exists within the request's owner scope.
// It is for the timeline, which like rims' stays readable (and can be noted) while the candidate is in the bin;
// everything else on a trashed candidate answers 404 through GetCandidate / LockCandidate(stateLive).
func (r *Repository) requireVisible(ctx context.Context, id int) error {
	var a sqlArgs
	conds := []string{"c.id = " + a.Add(id), ownerCond(ctx, "c", &a)}
	var one int
	err := r.pool.QueryRow(ctx, "SELECT 1 FROM candidates c"+where(conds...), a.vals...).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCandidateNotFound
	}
	return err
}

// PhoneHolder is the live candidate other than the one being written that holds a phone number, and whether the
// request may see it under its owner scope.
type PhoneHolder struct {
	Conflict
	InScope bool
}

// Visible is the holder to name in the 409, or nil when the request may not see it.
func (h *PhoneHolder) Visible() *Conflict {
	if !h.InScope {
		return nil
	}
	c := h.Conflict
	return &c
}

// FindPhoneHolder finds the live candidate other than exceptID that holds phone, if any. It looks at every
// owner on purpose, because the unique index does, but it says whether the holder is inside the request's
// owner scope: only then may the caller learn who it is.
func (r *Repository) FindPhoneHolder(ctx context.Context, phone string, exceptID int) (*PhoneHolder, error) {
	var a sqlArgs
	visible := ownerCond(ctx, "c", &a)
	if visible == "" {
		visible = "TRUE"
	}
	h := &PhoneHolder{}
	err := r.pool.QueryRow(ctx, `
		SELECT c.id, c.name, c.phone, (`+visible+`) FROM candidates c
		WHERE c.phone = `+a.Add(phone)+` AND c.id <> `+a.Add(exceptID)+` AND c.deleted_at IS NULL ORDER BY c.id LIMIT 1`, a.vals...).
		Scan(&h.ID, &h.Name, &h.Phone, &h.InScope)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return h, err
}

// ---------------------------------------------------------------- writing candidates

// InsertCandidate creates a candidate (pipeline, status 待审) and returns its id.
func (r *Repository) InsertCandidate(ctx context.Context, q Querier, req *CreateCandidateRequest, phone, createdBy string) (int, error) {
	var id int
	err := q.QueryRow(ctx, `
		INSERT INTO candidates (name, phone, email, base_city, district_code, job_id, resume_text, expected_salary,
			years_of_experience, age, source, stability_assessment, created_by_user_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
		req.Name, phone, req.Email, nullable(req.BaseCity), req.DistrictCode, req.JobID, req.ResumeText, req.ExpectedSalary,
		req.YearsOfExperience, req.Age, req.Source, req.StabilityAssessment, createdBy).Scan(&id)
	if isUniqueViolation(err, constraintActivePhone) {
		return 0, errPhoneUnique
	}
	if e := candidateDistrictError(err); e != nil {
		return 0, e
	}
	if err != nil {
		return 0, fmt.Errorf("insert candidate: %w", err)
	}
	return id, nil
}

// colVal is one column to update. Column names come from code, never from the request.
type colVal struct {
	Col string
	Val any
}

// UpdateColumns updates the given columns of a candidate (and updated_at). It never writes current_status.
func (r *Repository) UpdateColumns(ctx context.Context, q Querier, id int, sets []colVal) error {
	if len(sets) == 0 {
		return nil
	}
	var a sqlArgs
	parts := make([]string, 0, len(sets)+1)
	for _, s := range sets {
		parts = append(parts, s.Col+" = "+a.Add(s.Val))
	}
	parts = append(parts, "updated_at = now()")
	_, err := q.Exec(ctx, "UPDATE candidates SET "+strings.Join(parts, ", ")+" WHERE id = "+a.Add(id)+" AND deleted_at IS NULL", a.vals...)
	if isUniqueViolation(err, constraintActivePhone) {
		return errPhoneUnique
	}
	if e := candidateDistrictError(err); e != nil {
		return e
	}
	if err != nil {
		return fmt.Errorf("update candidate: %w", err)
	}
	return nil
}

// WriteStatus is the only statement that writes candidates.current_status; the service reaches it only through
// applyStatus, which also writes the timeline event. rej is nil for every status but 淘汰, which clears
// the rejection audit fields. by is who rejected; "" (a candidate declining through a public link) stores NULL.
func (r *Repository) WriteStatus(ctx context.Context, q Querier, id int, to Status, rej *Rejection, by string) error {
	if rej == nil {
		_, err := q.Exec(ctx, `
			UPDATE candidates SET current_status = $2, rejection_reason = NULL, rejection_note = NULL,
				rejected_at = NULL, rejected_by_user_id = NULL, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL`, id, string(to))
		return err
	}
	var note *string
	if rej.Note != "" {
		note = &rej.Note
	}
	_, err := q.Exec(ctx, `
		UPDATE candidates SET current_status = $2, rejection_reason = $3, rejection_note = $4,
			rejected_at = now(), rejected_by_user_id = NULLIF($5::text, ''), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id, string(to), rej.Reason, note, by)
	return err
}

// MoveToPool puts a candidate into the talent pool: no vacancy, the pool fields set, the status untouched.
func (r *Repository) MoveToPool(ctx context.Context, q Querier, id int, p PoolPatch, by string) error {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	_, err := q.Exec(ctx, `
		UPDATE candidates SET candidate_scope = $7, job_id = NULL, reserve_reason = $2, reserve_direction = $3,
			reserve_tags = to_jsonb($4::text[]), reserve_note = $5, reserved_at = now(), reserved_by_user_id = $6,
			updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id, p.Reason, p.Direction, tags, p.Note, by, string(ScopePool))
	return err
}

// HangOnJob puts a candidate on a vacancy; leavePool also takes it out of the talent pool and clears the pool
// fields (the database requires both to change in one statement).
func (r *Repository) HangOnJob(ctx context.Context, q Querier, id, jobID int, leavePool bool) error {
	if leavePool {
		_, err := q.Exec(ctx, `
			UPDATE candidates SET job_id = $2, candidate_scope = $3, reserve_reason = NULL, reserve_direction = NULL,
				reserve_tags = '[]', reserve_note = NULL, reserved_at = NULL, reserved_by_user_id = NULL, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL`, id, jobID, string(ScopePipeline))
		return err
	}
	_, err := q.Exec(ctx, `UPDATE candidates SET job_id = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id, jobID)
	return err
}

// SoftDelete moves a candidate to the recycle bin.
func (r *Repository) SoftDelete(ctx context.Context, q Querier, id int) error {
	_, err := q.Exec(ctx, `UPDATE candidates SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	return err
}

// Restore takes a candidate out of the recycle bin; errPhoneUnique when its phone number now belongs to a live
// candidate.
func (r *Repository) Restore(ctx context.Context, q Querier, id int) error {
	_, err := q.Exec(ctx, `UPDATE candidates SET deleted_at = NULL, updated_at = now() WHERE id = $1 AND deleted_at IS NOT NULL`, id)
	if isUniqueViolation(err, constraintActivePhone) {
		return errPhoneUnique
	}
	return err
}

// Purge deletes a candidate for good, with its interviews, offers, exams and timeline (ON DELETE CASCADE). It
// is the one real DELETE of this module: the recycle bin's "delete permanently". Only a trashed candidate is
// purged. It returns the storage key of the candidate's resume file ("" when it had none), which the caller
// deletes once the transaction has committed.
func (r *Repository) Purge(ctx context.Context, q Querier, id int) (fileKey string, err error) {
	var key *string
	err = q.QueryRow(ctx, `DELETE FROM candidates WHERE id = $1 AND deleted_at IS NOT NULL RETURNING resume_file_key`, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if key != nil {
		fileKey = *key
	}
	return fileKey, nil
}

// TrashedIDs lists the ids in the recycle bin that the request may see, newest deletion first.
func (r *Repository) TrashedIDs(ctx context.Context) ([]int, error) {
	var a sqlArgs
	rows, err := r.pool.Query(ctx, "SELECT c.id FROM candidates c"+where("c.deleted_at IS NOT NULL", ownerCond(ctx, "c", &a))+
		" ORDER BY c.deleted_at DESC, c.id DESC", a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list trashed ids: %w", err)
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// JobTitleAndTeam names a vacancy for events: its title and its team's name.
func (r *Repository) JobTitleAndTeam(ctx context.Context, q Querier, jobID int) (title, team string, err error) {
	err = q.QueryRow(ctx, `
		SELECT j.title, t.name FROM job_vacancies j JOIN recruit_project_teams t ON t.id = j.project_team_id
		WHERE j.id = $1`, jobID).Scan(&title, &team)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrJobNotFound
	}
	return title, team, err
}

// JobExists reports whether a vacancy exists.
func (r *Repository) JobExists(ctx context.Context, q Querier, jobID int) (bool, error) {
	var one int
	err := q.QueryRow(ctx, `SELECT 1 FROM job_vacancies WHERE id = $1`, jobID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// VisibleName is the name of a candidate (live or trashed) within the request's owner scope; nil when there is
// none, so a batch can name the items it reports without showing what the request may not see.
func (r *Repository) VisibleName(ctx context.Context, id int) (*string, error) {
	var a sqlArgs
	var name string
	err := r.pool.QueryRow(ctx, "SELECT c.name FROM candidates c"+where("c.id = "+a.Add(id), ownerCond(ctx, "c", &a)), a.vals...).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &name, nil
}
