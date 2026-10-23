package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// Grading (rims' grade_exam_stream). The choice questions are graded by code at submission and again here; the short
// answers and the code questions by the grader (the generation model); the totals, the dimensions and the
// recommendation by code. A grading that fails in any way stores nothing: the exam stays submitted and HR retries or
// reviews by hand. A grading may be repeated; HR's review is kept and applied again. One grading at a time per exam.

// ExamGradePlan is a grading that passed the checks that come before the stream opens (the lease is held).
type ExamGradePlan struct {
	Actor       Actor
	CandidateID int
	ExamID      int
}

// PrepareGrade checks that the exam is submitted (or graded), closes it first if its time ran out, and takes the
// grading lease: 409 RECRUIT_EXAM_GRADING when another grading holds it.
func (e *Exam) PrepareGrade(ctx context.Context, actor Actor, candidateID, examID int) (*ExamGradePlan, error) {
	e.closeOverdue(ctx, candidateID)
	if err := e.repo.requireLive(ctx, candidateID); err != nil {
		return nil, err
	}
	row, err := e.repo.GetExam(ctx, e.repo.pool, candidateID, examID)
	if err != nil {
		return nil, err
	}
	if row.Status != ExamSubmitted && row.Status != ExamGraded {
		return nil, ErrExamNotSubmitted
	}
	got, err := e.repo.AcquireGradeLease(ctx, examID)
	if err != nil {
		return nil, err
	}
	if !got {
		return nil, ErrExamGrading
	}
	return &ExamGradePlan{Actor: actor, CandidateID: candidateID, ExamID: examID}, nil
}

// RunGrade runs the grading and reports it on the stream: open, init, objective, calling, delta..., parsing, saved, or
// an error with a stable code. It always lets go of the lease.
func (e *Exam) RunGrade(ctx context.Context, p *ExamGradePlan, emit Emit) {
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := e.repo.ReleaseGradeLease(rctx, p.ExamID); err != nil {
			e.log.Error("release grade lease", zap.Int("exam_id", p.ExamID), zap.Error(err))
		}
	}()
	emit(examEvt("open", "exam_id", p.ExamID))
	emit(examEvt("init", "msg", "准备判卷上下文..."))

	row, err := e.repo.GetExam(ctx, e.repo.pool, p.CandidateID, p.ExamID)
	if err != nil {
		emit(errEvent(sseCodeExamNotFound))
		return
	}
	paper, err := row.paper()
	if err != nil {
		e.log.Error("read exam paper", zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	answers, err := row.savedAnswers()
	if err != nil {
		e.log.Error("read exam answers", zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	cand, err := e.repo.LoadExamCandidate(ctx, p.CandidateID)
	if err != nil {
		emit(errEvent(sseCodeNotFound))
		return
	}
	cfg, err := e.settings.ExamConfig(ctx)
	if err != nil {
		e.log.Error("read exam settings", zap.Error(err))
		emit(errEvent(sseCodeAIFailed))
		return
	}
	obj := gradeObjective(paper, answers)
	emit(examEvt("objective", "score", obj.Got, "full", obj.Full))

	jobTitle := cand.JobTitle
	if row.JobTitle != nil && *row.JobTitle != "" {
		jobTitle = *row.JobTitle
	}
	in := ExamGradeInput{Paper: paper, Answers: answers, JobTitle: jobTitle, JD: cand.JD, CandidateName: cand.Name,
		Objective: obj, Config: cfg, EnvModel: e.envModel}

	grading := &ExamGrading{Questions: map[int]ExamQuestionScore{}, Grader: graderCode}
	if len(subjectiveIDs(paper)) > 0 { // a paper of choices only is graded by code alone
		prog := ExamGradeProgress{
			Calling: func(model string) {
				emit(examEvt("calling", "model", model, "msg", fmt.Sprintf("正在连接 AI · 模型 %s · 判卷中 ...", model)))
			},
			Delta: func(text string, total int) { emit(examEvt("delta", "text", text, "total_len", total)) },
			Parsing: func(chars int) {
				emit(examEvt("parsing", "msg", fmt.Sprintf("判卷完成（%d 字符），正在解析 ...", chars)))
			},
		}
		grading, err = e.llm.Grade(ctx, in, prog)
		if cancelled(ctx, err) {
			return
		}
		if err != nil {
			e.log.Warn("exam grading failed", zap.Int("exam_id", p.ExamID), zap.Error(err))
			emit(errEvent(examFailureCode(err)))
			return
		}
	}
	shadow := e.runShadow(ctx, in, cfg, grading)
	if ctx.Err() != nil {
		return
	}

	var res *examGradeResult
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		// the review is read under the lock: HR may have scored a question while the model was working
		cur, err := e.repo.LockExam(ctx, tx, p.CandidateID, p.ExamID)
		if err != nil {
			return err
		}
		res = assembleExamGrade(grading, paper, answers, parseExamReview(cur.Review), cfg.HirePct, cfg.CautionPct)
		res.Shadow = shadow
		out, err := json.Marshal(res)
		if err != nil {
			return err
		}
		if err := e.repo.SaveGrade(ctx, tx, p.ExamID, examGrade{Total: res.TotalScore, Recommendation: res.Recommendation,
			Grader: grading.Grader, Result: out, GradedBy: &p.Actor.ID}); err != nil {
			return err
		}
		return e.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: p.CandidateID, Type: EventExamGraded,
			Content: examGradedContent(res.TotalScore, res.Recommendation), Operator: &p.Actor.ID})
	})
	switch {
	case cancelled(ctx, err):
		return
	case errors.Is(err, ErrExamNotFound):
		emit(errEvent(sseCodeExamNotFound))
		return
	case err != nil:
		e.log.Error("store exam grading", zap.Int("exam_id", p.ExamID), zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	emit(examEvt("saved", "exam_id", p.ExamID, "total_score", res.TotalScore, "recommendation", res.Recommendation, "grader", grading.Grader, "msg", "判卷结果已写入"))
}

// examFailureCode is failureCode with the failure that is specific to a whole answer: a reply cut off.
func examFailureCode(err error) string {
	if errors.Is(err, errExamTruncated) {
		return sseCodeAIFailed
	}
	return failureCode(err)
}

// ---------------------------------------------------------------- the shadow

// examShadow is what the point-by-point grader said, stored in grade_result.shadow.
type examShadow struct {
	Grader    string               `json:"grader"`
	Model     string               `json:"model,omitempty"`
	At        time.Time            `json:"at"`
	Error     string               `json:"error,omitempty"` // the code of the failure; then there are no questions
	Questions []examShadowQuestion `json:"questions,omitempty"`
}

type examShadowQuestion struct {
	ID          int               `json:"id"`
	Got         int               `json:"got"`
	Full        int               `json:"full"`
	LLMGot      *int              `json:"llm_got"`
	NeedsReview bool              `json:"needs_review"`
	Injection   float64           `json:"injection"`
	Points      []ExamPointResult `json:"points,omitempty"`
}

// runShadow lets the point-by-point grader grade the same answers when an administrator switched it on, and returns the
// record to store next to the real result; nil when it is off. It never fails the grading and never touches a score:
// its failure is recorded as an error code.
func (e *Exam) runShadow(ctx context.Context, in ExamGradeInput, cfg ExamConfig, real *ExamGrading) json.RawMessage {
	if cfg.GraderMode != examGraderShadow || e.shadow == nil {
		return nil
	}
	rec := examShadow{Grader: graderTypeSafe, At: time.Now().UTC()}
	g, err := e.shadow.Grade(ctx, in, ExamGradeProgress{})
	if err != nil {
		if cancelled(ctx, err) {
			return nil
		}
		e.log.Warn("shadow grading failed", zap.Error(err))
		rec.Error = failureCode(err)
	} else {
		rec.Model = g.Model
		for _, q := range in.Paper.Questions {
			s, ok := g.Questions[q.ID]
			if !ok || q.IsChoice() {
				continue
			}
			sq := examShadowQuestion{ID: q.ID, Got: min(max(s.Got, 0), q.Score), Full: q.Score, NeedsReview: s.NeedsReview, Injection: s.Injection, Points: s.Points}
			if r, ok := real.Questions[q.ID]; ok {
				got := r.Got
				sq.LLMGot = &got
			}
			rec.Questions = append(rec.Questions, sq)
		}
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return nil
	}
	return raw
}
