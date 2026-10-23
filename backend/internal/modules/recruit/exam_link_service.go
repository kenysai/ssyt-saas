package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// The public answer link: a candidate with no account opens the link HR gave them, starts the exam, answers (the
// answers are saved as they go) and hands it in.
//
// What protects it:
//   - the token is 32 random bytes and only its SHA-256 is stored: nobody guesses it, and a copy of the database
//     cannot open an exam;
//   - the clock is the server's and starts when the candidate presses "start" (a POST), not when the link is first
//     opened: a link preview or a virus scanner opening it starts nothing and gets no question. The deadline is kept in
//     the database; an exam is handed in by the candidate, by the browser at the end of its countdown, or by the server
//     (the last saved answers) once the deadline and a minute of grace have passed;
//   - one submission only: the update that closes an exam says "only if it is still being answered";
//   - an answer is checked against the paper at the door and an autosave is refused when an older one arrives late;
//   - the questions and the reference answers are never in a reply before "start", and the reference answers and the
//     scoring points never at all;
//   - a link that does not exist, belongs to a candidate in the recycle bin, or has the wrong shape is the same 404.

var errExamRateLimited = errors.New("exam link rate limited")

// ExamLinkGuard limits what one link may do: Allow says whether the link with this token hash may make one more
// request of the kind. nil allows everything.
type ExamLinkGuard interface {
	Allow(ctx context.Context, kind string, hash []byte) bool
}

// The kinds of request the guard counts.
const (
	linkKindView   = "view"
	linkKindStart  = "start"
	linkKindSave   = "save"
	linkKindSubmit = "submit"
)

// examPublicQuestion is a question as the candidate sees it: the stem and the options, nothing that grades it. It is a
// struct of its own (not the stored one with fields removed), so that a field added to the stored question can never
// reach the candidate by accident.
type examPublicQuestion struct {
	ID        int      `json:"id"`
	Type      string   `json:"type"`
	Dimension string   `json:"dimension"`
	Question  string   `json:"question"`
	Options   []string `json:"options,omitempty"`
	Language  string   `json:"language,omitempty"`
	Score     int      `json:"score"`
}

func publicQuestions(p ExamPaper) []examPublicQuestion {
	out := make([]examPublicQuestion, 0, len(p.Questions))
	for _, q := range p.Questions {
		out = append(out, examPublicQuestion{ID: q.ID, Type: q.Type, Dimension: q.Dimension, Question: q.Question, Options: q.Options,
			Language: q.Language, Score: q.Score})
	}
	return out
}

// ExamLinkView is the answer of GET /api/exam-link/:token: what the intro page shows. No question text, no clock.
type ExamLinkView struct {
	State         string     `json:"state"` // ready / in_progress / submitted
	CandidateName string     `json:"candidate_name,omitempty"`
	JobTitle      *string    `json:"job_title,omitempty"`
	Difficulty    string     `json:"difficulty,omitempty"`
	QuestionCount int        `json:"question_count,omitempty"`
	TotalScore    int        `json:"total_score,omitempty"`
	TimeLimitSecs int        `json:"time_limit_seconds"`
	DeadlineAt    *time.Time `json:"deadline_at,omitempty"`
	SubmittedAt   *time.Time `json:"submitted_at,omitempty"`
	ServerTime    time.Time  `json:"server_time"`
}

// ExamStartView is the answer of POST /start: the questions without anything that grades them, what was saved so far,
// and the deadline. Calling start again (a refresh, another device) returns the same.
type ExamStartView struct {
	Questions  []examPublicQuestion `json:"questions"`
	Answers    json.RawMessage      `json:"answers"`
	SaveSeq    int                  `json:"save_seq"`
	DeadlineAt *time.Time           `json:"deadline_at"`
	ServerTime time.Time            `json:"server_time"`
}

// ExamSaveRequest is an autosave.
type ExamSaveRequest struct {
	Answers map[string]any `json:"answers"`
	Seq     int            `json:"seq"`
	examCounters
}

// ExamSaveResult is its answer. Accepted is false when the save was not stored because a newer one already is.
type ExamSaveResult struct {
	Accepted   bool       `json:"accepted"`
	SavedAt    *time.Time `json:"saved_at"`
	DeadlineAt *time.Time `json:"deadline_at"`
}

// ExamSubmitRequest hands the exam in. Seq is the number of the last autosave plus one; absent, the answers are taken as
// the latest. TimeUsedSeconds is what the browser says it took (kept next to the server's own measure).
type ExamSubmitRequest struct {
	Answers         map[string]any `json:"answers"`
	Seq             *int           `json:"seq"`
	AutoSubmitted   bool           `json:"auto_submitted"`
	TimeUsedSeconds *int           `json:"time_used_seconds"`
	examCounters
}

// open finds the exam of a token and applies the limit of the link (which needs only the token's hash).
func (e *Exam) open(ctx context.Context, token, kind string, guard ExamLinkGuard) (*examLinkRow, error) {
	if !validExamToken(token) {
		return nil, ErrExamLinkInvalid
	}
	hash := hashExamToken(token)
	l, err := e.repo.LookupExamLink(ctx, e.repo.pool, hash, false)
	if err != nil {
		return nil, err
	}
	if guard != nil && !guard.Allow(ctx, kind, hash) {
		return nil, errExamRateLimited
	}
	return l, nil
}

// timedOut says that the exam is being answered and its deadline and grace have passed.
func (l *examLinkRow) timedOut() bool {
	return l.Status == ExamSent && l.StartedAt != nil && l.DeadlineAt != nil && l.DBNow.After(l.DeadlineAt.Add(examGraceSeconds*time.Second))
}

func (l *examLinkRow) submitted() bool { return l.Status == ExamSubmitted || l.Status == ExamGraded }

// refuse is the error of a request on an exam that cannot take it: submitted, out of time (the server closes it now),
// not started yet. start says whether the request is the start itself.
func (e *Exam) refuse(ctx context.Context, l *examLinkRow, start bool) error {
	switch {
	case l.submitted():
		return ErrExamAlreadySubmitted
	case l.timedOut():
		if _, err := e.closeOverdueExam(ctx, l.ID); err != nil {
			e.log.Error("close an exam whose time is up", zap.Int("exam_id", l.ID), zap.Error(err))
		}
		return ErrExamTimeUp
	case l.StartedAt == nil && l.TokenExpiry != nil && l.TokenExpiry.Before(l.DBNow):
		return ErrExamLinkExpired
	case l.StartedAt == nil && !start:
		return ErrExamNotStarted
	}
	return nil
}

// LinkView is what the intro page needs.
func (e *Exam) LinkView(ctx context.Context, token string, guard ExamLinkGuard) (*ExamLinkView, error) {
	l, err := e.open(ctx, token, linkKindView, guard)
	if err != nil {
		return nil, err
	}
	if l.timedOut() { // close it now: the page then says it is handed in
		if _, err := e.closeOverdueExam(ctx, l.ID); err != nil {
			e.log.Error("close an exam whose time is up", zap.Int("exam_id", l.ID), zap.Error(err))
		}
		if l, err = e.repo.LookupExamLink(ctx, e.repo.pool, hashExamToken(token), false); err != nil {
			return nil, err
		}
	}
	if l.submitted() {
		return &ExamLinkView{State: "submitted", SubmittedAt: l.SubmittedAt, ServerTime: l.DBNow}, nil
	}
	if l.StartedAt == nil && l.TokenExpiry != nil && l.TokenExpiry.Before(l.DBNow) {
		return nil, ErrExamLinkExpired
	}
	paper, err := l.paper()
	if err != nil {
		return nil, err
	}
	v := &ExamLinkView{State: "ready", CandidateName: l.CandidateName, JobTitle: l.JobTitle, Difficulty: l.Difficulty,
		QuestionCount: len(paper.Questions), TotalScore: paper.TotalScore, TimeLimitSecs: l.TimeLimitSecs, ServerTime: l.DBNow}
	if l.StartedAt != nil {
		v.State, v.DeadlineAt = "in_progress", l.DeadlineAt
	}
	return v, nil
}

// examMaxSeq is the highest save number accepted: an autosave every 15 seconds does not get near it in a day, and a
// number that the INTEGER column cannot hold must be a 400 of the field, not a database error.
const examMaxSeq = 1000000

// LinkStart starts the clock (once) and returns the questions. started says that this request started the clock (the
// audit trail records the start of an exam once, not every repeated call).
func (e *Exam) LinkStart(ctx context.Context, token string, guard ExamLinkGuard) (examID int, started bool, _ *ExamStartView, err error) {
	l, err := e.open(ctx, token, linkKindStart, guard)
	if err != nil {
		return 0, false, nil, err
	}
	if err := e.refuse(ctx, l, true); err != nil {
		return 0, false, nil, err
	}
	if l.StartedAt == nil {
		if started, err = e.repo.StartExam(ctx, e.repo.pool, l.ID); err != nil {
			return 0, false, nil, err
		}
		if l, err = e.repo.LookupExamLink(ctx, e.repo.pool, hashExamToken(token), false); err != nil { // also when somebody else started it first
			return 0, false, nil, err
		}
		if l.submitted() {
			return 0, false, nil, ErrExamAlreadySubmitted
		}
	}
	paper, err := l.paper()
	if err != nil {
		return 0, false, nil, err
	}
	return l.ID, started, &ExamStartView{Questions: publicQuestions(paper), Answers: l.Answers, SaveSeq: l.SaveSeq, DeadlineAt: l.DeadlineAt, ServerTime: l.DBNow}, nil
}

// LinkSave stores an autosave.
func (e *Exam) LinkSave(ctx context.Context, token string, req *ExamSaveRequest, guard ExamLinkGuard) (*ExamSaveResult, error) {
	l, err := e.open(ctx, token, linkKindSave, guard)
	if err != nil {
		return nil, err
	}
	if err := e.refuse(ctx, l, false); err != nil {
		return nil, err
	}
	paper, err := l.paper()
	if err != nil {
		return nil, err
	}
	if req.Seq < 1 || req.Seq > examMaxSeq {
		return nil, invalid("seq", "保存序号必须是正整数")
	}
	answers, err := cleanExamAnswers(paper, req.Answers)
	if err != nil {
		return nil, err
	}
	counters, err := req.examCounters.clean()
	if err != nil {
		return nil, err
	}
	rawAnswers, err := json.Marshal(answers)
	if err != nil {
		return nil, err
	}
	rawIntegrity, err := json.Marshal(counters.Integrity)
	if err != nil {
		return nil, err
	}
	at, err := e.repo.SaveExamAnswers(ctx, e.repo.pool, examSave{ID: l.ID, Seq: req.Seq, Answers: rawAnswers, Counters: counters, Integrity: rawIntegrity})
	if err != nil {
		return nil, err
	}
	if at == nil { // an older save, or the exam was handed in a moment ago
		cur, err := e.repo.LookupExamLink(ctx, e.repo.pool, hashExamToken(token), false)
		if err != nil {
			return nil, err
		}
		if cur.submitted() {
			return nil, ErrExamAlreadySubmitted
		}
		return &ExamSaveResult{Accepted: false, DeadlineAt: cur.DeadlineAt}, nil
	}
	return &ExamSaveResult{Accepted: true, SavedAt: at, DeadlineAt: l.DeadlineAt}, nil
}

// LinkSubmit hands the exam in and returns its id (for the audit trail). The choice questions are graded in the same
// transaction.
func (e *Exam) LinkSubmit(ctx context.Context, token string, req *ExamSubmitRequest, guard ExamLinkGuard) (int, error) {
	l, err := e.open(ctx, token, linkKindSubmit, guard)
	if err != nil {
		return 0, err
	}
	if err := e.refuse(ctx, l, false); err != nil {
		return 0, err
	}
	paper, err := l.paper()
	if err != nil {
		return 0, err
	}
	maxSeq := math.MaxInt32
	if req.Seq != nil {
		if *req.Seq < 1 || *req.Seq > examMaxSeq {
			return 0, invalid("seq", "保存序号必须是正整数")
		}
		maxSeq = *req.Seq
	}
	if t := req.TimeUsedSeconds; t != nil && (*t < 0 || *t > examMaxSecondsValue) {
		return 0, invalid("time_used_seconds", "用时超出范围")
	}
	// a submission that carries no answers at all (the field is absent, not empty) hands in what was saved last: it must
	// not wipe the autosaved answers
	given := req.Answers
	if given == nil {
		if given, err = l.savedAnswers(); err != nil {
			return 0, err
		}
	}
	answers, err := cleanExamAnswers(paper, given)
	if err != nil {
		return 0, err
	}
	counters, err := req.examCounters.clean()
	if err != nil {
		return 0, err
	}
	counters.Integrity.ClientUsed = req.TimeUsedSeconds

	now := l.DBNow
	used := max(0, int(now.Sub(*l.StartedAt).Seconds()))
	late := 0
	if l.DeadlineAt != nil && now.After(*l.DeadlineAt) {
		late = int(now.Sub(*l.DeadlineAt).Seconds())
	}
	kind := submitCandidate
	if req.AutoSubmitted {
		kind = submitClientTimeout
	}
	obj := gradeObjective(paper, answers)
	signals, err := json.Marshal(computeExamSignals(paper, answers, counters.Integrity, late, used, req.TimeUsedSeconds))
	if err != nil {
		return 0, err
	}
	rawAnswers, err := json.Marshal(answers)
	if err != nil {
		return 0, err
	}
	rawIntegrity, err := json.Marshal(counters.Integrity)
	if err != nil {
		return 0, err
	}

	var done bool
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		done, err = e.repo.SubmitExam(ctx, tx, examSubmit{ID: l.ID, Answers: rawAnswers, Kind: kind, Auto: req.AutoSubmitted, LateSeconds: late,
			UsedSeconds: used, ObjectiveScore: obj.Got, ObjectiveFull: obj.Full, Signals: signals, Counters: counters, Integrity: rawIntegrity, MaxSeq: maxSeq})
		if err != nil || !done {
			return err
		}
		return e.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: l.CandidateID, Type: EventExamSubmitted, Content: examSubmittedContent(kind)})
	})
	if err != nil {
		return 0, err
	}
	if done {
		return l.ID, nil
	}
	// nothing was updated: somebody handed it in first, the time ran out meanwhile, or an autosave newer than this
	// submission is stored
	cur, err := e.repo.LookupExamLink(ctx, e.repo.pool, hashExamToken(token), false)
	if err != nil {
		return 0, err
	}
	if err := e.refuse(ctx, cur, false); err != nil {
		return 0, err
	}
	return 0, invalid("seq", "保存序号已过期")
}
