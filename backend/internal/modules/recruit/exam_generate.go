package recruit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// Making an exam (rims' generate_exam_stream): the model writes a paper for this candidate from the resume and the
// vacancy, a stream shows the progress, the paper is checked and normalised by code and stored as a draft. Nothing is
// stored when the model fails, returns nothing usable, or the client goes away.

const (
	examMinResumeRunes  = 40 // the least resume text worth making an exam from (the intake's analysis uses the same)
	examMaxPerCandidate = 10 // exams of one candidate; making one is a paid call
)

// ExamGeneratePlan is a request that passed the checks that come before the stream opens.
type ExamGeneratePlan struct {
	Actor         Actor
	Candidate     *examCandidate
	Difficulty    string
	Spec          examSpec
	TimeLimitSecs int
}

func countOf(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

// PrepareGenerate checks the request, the candidate (404 for one that is out of scope or in the recycle bin), that the
// resume has text to work from and that the candidate does not have too many exams already: all plain JSON errors.
func (e *Exam) PrepareGenerate(ctx context.Context, actor Actor, candidateID int, req *GenerateExamRequest) (*ExamGeneratePlan, error) {
	diff := "中级"
	if req.Difficulty != nil {
		diff = strings.TrimSpace(*req.Difficulty)
	}
	okDiff := false
	for _, d := range examDifficulties {
		okDiff = okDiff || d == diff
	}
	if !okDiff {
		return nil, invalid("difficulty", "难度必须是初级、中级或高级")
	}
	spec := examSpec{Single: countOf(req.SingleChoice, 3), Multiple: countOf(req.MultipleChoice, 0), Short: countOf(req.ShortAnswer, 4), Code: countOf(req.Code, 1)}
	for _, c := range []struct{ n, max int }{{spec.Single, 20}, {spec.Multiple, 20}, {spec.Short, 20}, {spec.Code, 10}} {
		if c.n < 0 || c.n > c.max {
			return nil, invalid("counts", "各题型的数量超出范围（单选、多选、简答 0–20，代码 0–10）")
		}
	}
	if spec.total() > examMaxQuestions {
		return nil, invalid("counts", fmt.Sprintf("题目总数不能超过 %d", examMaxQuestions))
	}
	limit := countOf(req.TimeLimitMinutes, 0)
	if limit < 0 || limit > examMaxDurationMin {
		return nil, invalid("time_limit_minutes", fmt.Sprintf("限时必须在 0 到 %d 分钟之间", examMaxDurationMin))
	}
	cand, err := e.repo.LoadExamCandidate(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	if runeLen(strings.Join(strings.Fields(cand.Resume), "")) < examMinResumeRunes {
		return nil, ErrExamNoResume
	}
	n, err := e.repo.ExamCount(ctx, e.repo.pool, candidateID)
	if err != nil {
		return nil, err
	}
	if n >= examMaxPerCandidate {
		return nil, ErrExamTooMany
	}
	return &ExamGeneratePlan{Actor: actor, Candidate: cand, Difficulty: diff, Spec: spec, TimeLimitSecs: limit * 60}, nil
}

// RunGenerate runs the generation and reports it on the stream: open, init, calling, delta..., parsing, saved, or an
// error with a stable code. The AI's failure details go to the log, never to the client.
func (e *Exam) RunGenerate(ctx context.Context, p *ExamGeneratePlan, emit Emit) {
	emit(examEvt("open", "candidate_id", p.Candidate.ID))
	emit(examEvt("init", "msg", "准备出题上下文..."))
	if !e.ai.Configured() {
		emit(errEvent(sseCodeAINotConfig))
		return
	}
	cfg, err := e.settings.ExamConfig(ctx)
	if err != nil {
		e.log.Error("read exam settings", zap.Error(err))
		emit(errEvent(sseCodeAIFailed))
		return
	}
	model := modelName(cfg.Generate.Model, e.envModel)
	emit(examEvt("calling", "model", model, "msg", fmt.Sprintf("正在连接 AI · 模型 %s · 出题中 ...", model)))

	resume := examRedactContacts(p.Candidate.Resume, p.Candidate.Name)
	user := buildExamGenerateUserPrompt(resume, p.Candidate.JD, p.Candidate.JobTitle, p.Difficulty, p.Spec)
	content, truncated, err := examComplete(ctx, e.ai, "exam_generate", callOpts(cfg.Generate.Model, cfg.Generate.Temperature, cfg.Generate.MaxTokens),
		cfg.Generate.Prompt, user, func(chunk string, total int) { emit(examEvt("delta", "text", chunk, "total_len", total)) })
	if cancelled(ctx, err) {
		return
	}
	if err != nil {
		e.log.Warn("exam generation failed", zap.Int("candidate_id", p.Candidate.ID), zap.Error(err))
		emit(errEvent(failureCode(err)))
		return
	}
	emit(examEvt("parsing", "msg", fmt.Sprintf("出题完成（%d 字符），正在解析 ...", utf8.RuneCountInString(content))))
	if truncated {
		e.log.Warn("exam generation was cut off by the token limit", zap.Int("candidate_id", p.Candidate.ID))
		emit(errEvent(sseCodeAIFailed))
		return
	}
	data, _ := RepairJSON(content)
	paper := normalizeExamPaper(data)
	if len(paper.Questions) == 0 {
		emit(errEvent(sseCodeAIEmpty))
		return
	}
	limit := p.TimeLimitSecs
	if limit == 0 {
		limit = paper.DurationMinutes * 60
	}

	var id int
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := e.repo.LockCandidate(ctx, tx, p.Candidate.ID, stateLive); err != nil {
			return err
		}
		n, err := e.repo.ExamCount(ctx, tx, p.Candidate.ID)
		if err != nil {
			return err
		}
		if n >= examMaxPerCandidate {
			return ErrExamTooMany
		}
		id, err = e.repo.InsertExam(ctx, tx, newExam{CandidateID: p.Candidate.ID, JobID: p.Candidate.JobID, JobTitle: p.Candidate.JobTitle,
			Difficulty: p.Difficulty, Paper: paper, TimeLimitSecs: limit, CreatedBy: p.Actor.ID})
		return err
	})
	switch {
	case cancelled(ctx, err):
		return
	case errors.Is(err, ErrCandidateNotFound):
		emit(errEvent(sseCodeNotFound))
		return
	case errors.Is(err, ErrExamTooMany):
		emit(errEvent(sseCodeExamTooMany))
		return
	case err != nil:
		e.log.Error("store exam", zap.Int("candidate_id", p.Candidate.ID), zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	emit(examEvt("saved", "exam_id", id, "question_count", len(paper.Questions), "total_score", paper.TotalScore, "msg", "题目已生成，可发送给候选人"))
}

// examEvt builds an event of the exam streams: stage, then key/value pairs.
func examEvt(stage string, kv ...any) Event { return evt(stage, kv...) }
