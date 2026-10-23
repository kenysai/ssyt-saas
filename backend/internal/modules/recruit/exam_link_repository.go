package recruit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The SQL behind the public answer link. An exam is found by the SHA-256 of its token and nothing else.

// examGraceSeconds is how long after the deadline a submission is still accepted (a slow connection, a clock that is
// a little off); after it the server closes the exam itself with the last saved answers.
const examGraceSeconds = 60

// examLinkRow is an exam as the link needs it.
type examLinkRow struct {
	ID, CandidateID                          int
	Status                                   ExamStatus
	TokenExpiry                              *time.Time
	StartedAt, DeadlineAt, SubmittedAt       *time.Time
	SaveSeq, TimeLimitSecs                   int
	Difficulty                               string
	JobTitle                                 *string
	CandidateName                            string
	Questions, Answers, Integrity            []byte
	SwitchCount, PasteCount, FullscreenExits int
	// DBNow is the database's clock at the time of the read: every comparison with a stored time uses it, so that the
	// application server's clock never matters.
	DBNow time.Time
}

const examLinkColumns = `e.id, e.candidate_id, e.status, e.token_expiry, e.started_at, e.deadline_at, e.submitted_at, e.save_seq,
	e.time_limit_seconds, e.difficulty, e.job_title, c.name, e.questions, e.answers, e.integrity, e.switch_count, e.paste_count,
	e.fullscreen_exits, now()`

const examLinkFrom = ` FROM written_exams e JOIN candidates c ON c.id = e.candidate_id`

func scanExamLink(row pgx.Row) (*examLinkRow, error) {
	l := &examLinkRow{}
	err := row.Scan(&l.ID, &l.CandidateID, &l.Status, &l.TokenExpiry, &l.StartedAt, &l.DeadlineAt, &l.SubmittedAt, &l.SaveSeq,
		&l.TimeLimitSecs, &l.Difficulty, &l.JobTitle, &l.CandidateName, &l.Questions, &l.Answers, &l.Integrity, &l.SwitchCount,
		&l.PasteCount, &l.FullscreenExits, &l.DBNow)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrExamLinkInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("read exam link: %w", err)
	}
	return l, nil
}

// paper reads the questions column.
func (l *examLinkRow) paper() (ExamPaper, error) {
	return (&examRow{ID: l.ID, Questions: l.Questions}).paper()
}

// savedAnswers reads the answers column.
func (l *examLinkRow) savedAnswers() (map[string]any, error) {
	return (&examRow{ID: l.ID, Answers: l.Answers}).savedAnswers()
}

// LookupExamLink finds the exam whose link hash is hash. ErrExamLinkInvalid when there is none, and also when the
// candidate is in the recycle bin or out of the context's owner scope (the public routes pass an unrestricted
// context): the answer never says which. forUpdate also locks the exam row.
func (r *Repository) LookupExamLink(ctx context.Context, q Querier, hash []byte, forUpdate bool) (*examLinkRow, error) {
	var a sqlArgs
	w := where("e.access_token_hash = "+a.Add(hash), NotDeleted("c"), ownerCond(ctx, "c", &a))
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE OF e"
	}
	return scanExamLink(q.QueryRow(ctx, "SELECT "+examLinkColumns+examLinkFrom+w+lock, a.vals...))
}

// StartExam starts the clock: started_at is now and the deadline is the limit later (or the link's expiry when the exam
// has no limit). It only does so for an exam that is sent and was not started; it returns false when it was already.
func (r *Repository) StartExam(ctx context.Context, q Querier, id int) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE written_exams SET started_at = now(),
		deadline_at = CASE WHEN time_limit_seconds > 0 THEN now() + make_interval(secs => time_limit_seconds) ELSE token_expiry END,
		updated_at = now()
		WHERE id = $1 AND status = 'sent' AND started_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("start exam: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// examSave is an autosave.
type examSave struct {
	ID        int
	Seq       int
	Answers   []byte
	Counters  examCounters
	Integrity []byte
}

// SaveExamAnswers stores an autosave when its number is higher than the last one stored: a save that arrives late
// (an older number) changes nothing. The counters only grow. It returns the time of the save, or nil when it was not
// stored.
func (r *Repository) SaveExamAnswers(ctx context.Context, q Querier, s examSave) (*time.Time, error) {
	var at time.Time
	err := q.QueryRow(ctx, `UPDATE written_exams SET answers = $2, save_seq = $3, answers_saved_at = now(),
		switch_count = GREATEST(switch_count, $4), paste_count = GREATEST(paste_count, $5),
		fullscreen_exits = GREATEST(fullscreen_exits, $6), integrity = $7, updated_at = now()
		WHERE id = $1 AND status = 'sent' AND started_at IS NOT NULL AND save_seq < $3
		RETURNING answers_saved_at`, s.ID, s.Answers, s.Seq, s.Counters.SwitchCount, s.Counters.PasteCount, s.Counters.FullscreenExits, s.Integrity).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("save exam answers: %w", err)
	}
	return &at, nil
}

// examSubmit is the closing of an exam.
type examSubmit struct {
	ID                            int
	Answers                       []byte
	Kind                          string
	Auto                          bool
	LateSeconds, UsedSeconds      int
	ObjectiveScore, ObjectiveFull int
	Signals                       []byte
	Counters                      examCounters
	Integrity                     []byte
	MaxSeq                        int // the submission is refused when an autosave with a higher number is stored
}

// SubmitExam closes an exam: it is submitted only if it is still being answered (sent and started, not submitted by
// someone else a moment ago) and no autosave newer than the submission is stored; the update says so by affecting no
// row (false). One submission wins however many arrive at once.
func (r *Repository) SubmitExam(ctx context.Context, tx pgx.Tx, s examSubmit) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE written_exams SET status = 'submitted', answers = $2, submitted_at = now(), submit_kind = $3,
		auto_submitted = $4, late_seconds = $5, time_used_seconds = $6, objective_score = $7, objective_full = $8, signals = $9,
		switch_count = GREATEST(switch_count, $10), paste_count = GREATEST(paste_count, $11),
		fullscreen_exits = GREATEST(fullscreen_exits, $12), integrity = $13, updated_at = now()
		WHERE id = $1 AND status = 'sent' AND started_at IS NOT NULL AND save_seq <= $14`,
		s.ID, s.Answers, s.Kind, s.Auto, s.LateSeconds, s.UsedSeconds, s.ObjectiveScore, s.ObjectiveFull, s.Signals,
		s.Counters.SwitchCount, s.Counters.PasteCount, s.Counters.FullscreenExits, s.Integrity, s.MaxSeq)
	if err != nil {
		return false, fmt.Errorf("submit exam: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// overdueCondition: an exam being answered whose deadline and grace have passed.
var overdueCondition = fmt.Sprintf(`e.status = 'sent' AND e.started_at IS NOT NULL AND e.deadline_at + make_interval(secs => %d) < now()`, examGraceSeconds)

// OverdueExamIDs lists exams that should have been closed already (candidateID 0 = every candidate's), the oldest
// deadline first.
func (r *Repository) OverdueExamIDs(ctx context.Context, candidateID, limit int) ([]int, error) {
	var a sqlArgs
	conds := []string{overdueCondition}
	if candidateID > 0 {
		conds = append(conds, "e.candidate_id = "+a.Add(candidateID))
	}
	rows, err := r.pool.Query(ctx, `SELECT e.id FROM written_exams e`+where(conds...)+` ORDER BY e.deadline_at, e.id LIMIT `+a.Add(limit), a.vals...)
	if err != nil {
		return nil, fmt.Errorf("find overdue exams: %w", err)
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

// LockOverdueExam takes an overdue exam FOR UPDATE, skipping one that another worker holds; nil when it is not (or no
// longer) overdue or is held.
func (r *Repository) LockOverdueExam(ctx context.Context, tx pgx.Tx, id int) (*examLinkRow, error) {
	l, err := scanExamLink(tx.QueryRow(ctx, "SELECT "+examLinkColumns+examLinkFrom+
		" WHERE e.id = $1 AND "+overdueCondition+" FOR UPDATE OF e SKIP LOCKED", id))
	if errors.Is(err, ErrExamLinkInvalid) {
		return nil, nil
	}
	return l, err
}
