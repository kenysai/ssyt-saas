package recruit

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// Exam is the written exam: HR's side (make a paper, send the link, grade, review) and the candidate's public link.
// It lives next to the Service and shares its repository.
type Exam struct {
	repo     *Repository
	ai       aiClient
	settings *SettingsStore
	envModel string
	llm      ExamGrader // the grader whose result counts
	shadow   ExamGrader // the point-by-point grader, run only when exam_grader_mode asks for it
	log      *zap.Logger
}

// NewExam creates the exam. ts is the TypeSafe client (it may be unconfigured: the shadow grader is only used when an
// administrator switches it on and TypeSafe is configured).
func NewExam(repo *Repository, ai aiClient, settings *SettingsStore, envModel string, ts examTypeSafe, log *zap.Logger) *Exam {
	if log == nil {
		log = zap.NewNop()
	}
	return &Exam{
		repo: repo, ai: ai, settings: settings, envModel: envModel, log: log,
		llm:    &LLMExamGrader{Client: ai, Log: log},
		shadow: &TypeSafeExamGrader{Client: ts},
	}
}

// Sweeper returns the background closer of exams whose time has run out.
func (e *Exam) Sweeper() *ExamSweeper { return newExamSweeper(e) }

// ---------------------------------------------------------------- reading

// view is what HR sees of an exam. The shadow record of the point-by-point grader is shown to an administrator only.
func (e *Exam) view(r *examRow, now time.Time, admin bool) ExamView {
	return ExamView{
		ID: r.ID, CandidateID: r.CandidateID, JobID: r.JobID, JobTitle: r.JobTitle, Status: r.Status,
		DisplayState: examDisplayState(r.Status, r.StartedAt, r.TokenExpiry, now), Difficulty: r.Difficulty,
		Questions: r.Questions, Answers: r.Answers, TimeLimitSecs: r.TimeLimitSecs, StartedAt: r.StartedAt, DeadlineAt: r.DeadlineAt,
		SubmittedAt: r.SubmittedAt, SubmitKind: r.SubmitKind, LateSeconds: r.LateSeconds, TimeUsedSecs: r.TimeUsedSecs,
		AutoSubmitted: r.AutoSubmitted, SwitchCount: r.SwitchCount, PasteCount: r.PasteCount, FullscreenExits: r.FullscreenExits,
		Integrity: r.Integrity, Signals: r.Signals, ObjectiveScore: r.ObjectiveScore, ObjectiveFull: r.ObjectiveFull,
		TotalScore: r.TotalScore, Recommendation: r.Recommendation, GradeResult: gradeResultFor(r.GradeResult, admin),
		Review: r.Review, Grader: r.Grader, HasLink: r.HasLink, TokenExpiry: r.TokenExpiry, SentAt: r.SentAt, GradedAt: r.GradedAt,
		CreatedAt: r.CreatedAt, CreatedByName: r.CreatedByName,
	}
}

// gradeResultFor drops the shadow record for anyone but an administrator.
func gradeResultFor(raw []byte, admin bool) json.RawMessage {
	if len(raw) == 0 || admin {
		return raw
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	if _, ok := m["shadow"]; !ok {
		return raw
	}
	delete(m, "shadow")
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// List returns a candidate's exams, newest first. An exam whose time ran out is closed first, so that none is shown as
// being answered when it should have been handed in.
func (e *Exam) List(ctx context.Context, candidateID int, admin bool) ([]ExamView, error) {
	if err := e.repo.requireLive(ctx, candidateID); err != nil {
		return nil, err
	}
	e.closeOverdue(ctx, candidateID)
	rows, err := e.repo.ListExams(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]ExamView, 0, len(rows))
	for _, r := range rows {
		out = append(out, e.view(r, now, admin))
	}
	return out, nil
}

func (e *Exam) viewOf(ctx context.Context, q Querier, candidateID, examID int, admin bool) (*ExamView, error) {
	r, err := e.repo.GetExam(ctx, q, candidateID, examID)
	if err != nil {
		return nil, err
	}
	v := e.view(r, time.Now(), admin)
	return &v, nil
}

// ---------------------------------------------------------------- send

// Send gives the exam a new link and returns it: the only time the token is shown, the database holds its hash. An
// earlier link stops working. A submitted exam cannot be sent; one the candidate is answering is only re-linked with
// force (the page they have open stops working; the clock does not restart).
func (e *Exam) Send(ctx context.Context, actor Actor, candidateID, examID int, force bool) (*ExamLink, error) {
	e.closeOverdue(ctx, candidateID)
	cfg, err := e.settings.ExamConfig(ctx)
	if err != nil {
		return nil, err
	}
	token, hash, err := newExamToken()
	if err != nil {
		return nil, err
	}
	expiry := time.Now().Add(time.Duration(cfg.TokenTTLDays) * 24 * time.Hour)
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		row, err := e.repo.LockExam(ctx, tx, candidateID, examID)
		if err != nil {
			return err
		}
		if row.Status == ExamSubmitted || row.Status == ExamGraded {
			return ErrExamSendSubmitted
		}
		if row.StartedAt != nil && !force {
			return ErrExamInProgress
		}
		paper, err := row.paper()
		if err != nil {
			return err
		}
		if err := e.repo.SetExamLink(ctx, tx, examID, hash, expiry); err != nil {
			return err
		}
		return e.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: candidateID, Type: EventExamSent,
			Content: examSentContent(row.Difficulty, len(paper.Questions)), Operator: &actor.ID})
	})
	if err != nil {
		return nil, err
	}
	return &ExamLink{Link: examLinkPath + token, Expiry: expiry}, nil
}

// Delete removes an exam: the link stops working and any answers are gone.
func (e *Exam) Delete(ctx context.Context, candidateID, examID int) error {
	return e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		return e.repo.DeleteExam(ctx, tx, candidateID, examID)
	})
}

// ---------------------------------------------------------------- review

const examMaxReviewComment = 2000

// Review records HR's scores for questions (and, if given, HR's own recommendation) and adds everything up again.
// The grader's scores and comments stay as they were. A submitted exam whose short answers and code questions all
// have a score now is graded (by hand): that is the way out when no grader is available.
func (e *Exam) Review(ctx context.Context, actor Actor, candidateID, examID int, req *ReviewExamRequest, admin bool) (*ExamView, error) {
	if req.Recommendation != nil {
		switch *req.Recommendation {
		case "", RecHire, RecCaution, RecReject:
		default:
			return nil, invalid("recommendation", "推荐结论不正确")
		}
	}
	cfg, err := e.settings.ExamConfig(ctx)
	if err != nil {
		return nil, err
	}
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		row, err := e.repo.LockExam(ctx, tx, candidateID, examID)
		if err != nil {
			return err
		}
		if row.Status != ExamSubmitted && row.Status != ExamGraded {
			return ErrExamReviewState
		}
		paper, err := row.paper()
		if err != nil {
			return err
		}
		answers, err := row.savedAnswers()
		if err != nil {
			return err
		}
		review, err := applyReviewRequest(parseExamReview(row.Review), paper, req)
		if err != nil {
			return err
		}
		now := time.Now()
		review.By, review.At = actor.ID, &now
		raw, err := json.Marshal(review)
		if err != nil {
			return err
		}
		if err := e.repo.SaveReview(ctx, tx, examID, raw); err != nil {
			return err
		}

		var res examGradeResult
		if row.Status == ExamGraded && json.Unmarshal(row.GradeResult, &res) == nil {
			recomputeExamGrade(&res, paper, review, cfg.HirePct, cfg.CautionPct)
			out, err := json.Marshal(res)
			if err != nil {
				return err
			}
			return e.repo.UpdateGradeResult(ctx, tx, examID, res.TotalScore, res.Recommendation, out)
		}
		// not graded yet: HR's scores are the grading once every question that needs one has a score
		manual := assembleExamGrade(&ExamGrading{Questions: map[int]ExamQuestionScore{}, Grader: graderManual}, paper, answers, review, cfg.HirePct, cfg.CautionPct)
		if !subjectiveScored(manual, paper, review) {
			return nil
		}
		out, err := json.Marshal(manual)
		if err != nil {
			return err
		}
		if err := e.repo.SaveGrade(ctx, tx, examID, examGrade{Total: manual.TotalScore, Recommendation: manual.Recommendation,
			Grader: graderManual, Result: out, GradedBy: &actor.ID}); err != nil {
			return err
		}
		return e.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: candidateID, Type: EventExamGraded,
			Content: examGradedContent(manual.TotalScore, manual.Recommendation), Operator: &actor.ID})
	})
	if err != nil {
		return nil, err
	}
	return e.viewOf(ctx, e.repo.pool, candidateID, examID, admin)
}

// applyReviewRequest merges the request into the review that is stored: a null question takes its override away, a
// score replaces it; the scores must be whole numbers from 0 to the full score of the question.
func applyReviewRequest(cur examReview, p ExamPaper, req *ReviewExamRequest) (examReview, error) {
	if cur.Questions == nil {
		cur.Questions = map[string]examReviewQ{}
	}
	for key, rq := range req.Questions {
		id, err := strconv.Atoi(key)
		q, ok := p.find(id)
		if err != nil || !ok || strconv.Itoa(id) != key {
			return cur, invalid("questions", "题目不属于这套试卷")
		}
		if rq == nil {
			delete(cur.Questions, key)
			continue
		}
		if rq.Got == nil || *rq.Got < 0 || *rq.Got > q.Score {
			return cur, invalid("got", "得分必须是 0 到该题满分之间的整数")
		}
		comment := strings.TrimSpace(rq.Comment)
		if strings.ContainsRune(comment, 0) {
			return cur, invalid("comment", "内容含有无法保存的字符")
		}
		if runeLen(comment) > examMaxReviewComment {
			return cur, tooLong("comment", examMaxReviewComment, "评语不能超过 2000 个字符")
		}
		cur.Questions[key] = examReviewQ{Got: *rq.Got, Comment: comment}
	}
	if req.Recommendation != nil {
		cur.Recommendation = *req.Recommendation
	}
	return cur, nil
}

// ---------------------------------------------------------------- the candidate's interview questions

const (
	maxInterviewQuestionRunes = 2000
	maxInterviewSourceRunes   = 64
)

type interviewQuestionItem struct {
	Question string `json:"question"`
}

func questionOf(raw json.RawMessage) string {
	var it interviewQuestionItem
	_ = json.Unmarshal(raw, &it)
	return it.Question
}

// AddInterviewQuestion adds a question to the candidate's list of questions to ask in an interview (the feedback
// page of M3 shows it to the interviewer). The same question twice is added once.
func (e *Exam) AddInterviewQuestion(ctx context.Context, candidateID int, req *InterviewQuestionRequest) (*InterviewQuestions, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return nil, invalid("question", "问题不能为空")
	}
	if runeLen(q) > maxInterviewQuestionRunes {
		return nil, tooLong("question", maxInterviewQuestionRunes, "问题不能超过 2000 个字符")
	}
	src := strings.TrimSpace(req.Source)
	if runeLen(src) > maxInterviewSourceRunes {
		return nil, tooLong("source", maxInterviewSourceRunes, "来源不能超过 64 个字符")
	}
	var list []json.RawMessage
	err := e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		var err error
		if list, err = e.repo.InterviewQuestionList(ctx, tx, candidateID); err != nil {
			return err
		}
		for _, it := range list {
			if questionOf(it) == q {
				return nil
			}
		}
		item, err := json.Marshal(map[string]string{"question": q, "source": src})
		if err != nil {
			return err
		}
		list = append(list, item)
		return e.repo.SetInterviewQuestionList(ctx, tx, candidateID, list)
	})
	if err != nil {
		return nil, err
	}
	return interviewQuestionsOf(list)
}

// RemoveInterviewQuestion removes the question at index idx, provided it is the question the caller saw there: when two
// people work on the list, a stale index must not remove somebody else's question.
func (e *Exam) RemoveInterviewQuestion(ctx context.Context, candidateID, idx int, req *RemoveInterviewQuestionRequest) (*InterviewQuestions, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return nil, invalid("question", "问题不能为空")
	}
	var list []json.RawMessage
	err := e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, candidateID, stateLive); err != nil {
			return err
		}
		var err error
		if list, err = e.repo.InterviewQuestionList(ctx, tx, candidateID); err != nil {
			return err
		}
		if idx < 0 || idx >= len(list) || questionOf(list[idx]) != q {
			return ErrInterviewQuestionChanged
		}
		list = append(list[:idx:idx], list[idx+1:]...)
		return e.repo.SetInterviewQuestionList(ctx, tx, candidateID, list)
	})
	if err != nil {
		return nil, err
	}
	return interviewQuestionsOf(list)
}

func interviewQuestionsOf(list []json.RawMessage) (*InterviewQuestions, error) {
	if list == nil {
		list = []json.RawMessage{}
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	return &InterviewQuestions{List: raw}, nil
}
