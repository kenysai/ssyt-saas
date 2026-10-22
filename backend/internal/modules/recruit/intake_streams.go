package recruit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------- re-uploading a resume

// ReuploadPlan is a re-upload that passed the checks that come before the stream opens.
type ReuploadPlan struct {
	ID       int
	Actor    Actor
	Kind     resumetext.Kind
	SafeName string
	Data     []byte
}

// PrepareReupload checks the file and that the candidate is there for the requester (404 otherwise, and for one
// in the recycle bin).
func (in *Intake) PrepareReupload(ctx context.Context, actor Actor, id int, filename string, data []byte) (*ReuploadPlan, error) {
	if len(data) == 0 {
		return nil, ErrFileRequired
	}
	if _, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, id); err != nil {
		return nil, err
	}
	kind, err := detectFile(filename, data, in.visionModel(ctx) != "")
	if err != nil {
		return nil, err
	}
	return &ReuploadPlan{ID: id, Actor: actor, Kind: kind, SafeName: resumetext.SanitizeFilename(filename), Data: data}, nil
}

// RunReupload replaces a candidate's resume (rims' reupload_resume_stream): the new file is read and cleaned like
// an upload, the candidate keeps its status, interviews and offers but gets the new text, file and structured
// fields, loses its analysis results, and is queued for a new analysis. A field the new resume does not say
// keeps its value (the name, too: rims overwrote it with the file name when the cleaning had failed). The old
// file is deleted once the new one is in place. A new phone number that another candidate holds is refused.
func (in *Intake) RunReupload(ctx context.Context, p *ReuploadPlan, emit Emit) {
	emit(evt("open", "filename", p.SafeName))
	text, code := in.readResume(ctx, p.Kind, p.Data, emit)
	if ctx.Err() != nil {
		return
	}
	if code != "" {
		emit(errEvent(code))
		return
	}
	n := textRunes(text)
	emit(evt("text_extracted", "length", n, "preview", previewOf(text), "msg", fmt.Sprintf("已抽取简历正文 %d 字符", n)))
	if n < resumetext.MinTextRunes {
		emit(errEvent(sseCodeTextTooShort))
		return
	}
	clean := in.ai.Clean(ctx, text, emit)
	if clean.Canceled || ctx.Err() != nil {
		return
	}
	cur, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, p.ID)
	if err != nil {
		emit(errEvent(sseCodeNotFound))
		return
	}
	phone := resolvePhone(clean.Basics.Phone, text)
	newPhone := ""
	if !IsPlaceholderPhone(phone) && phone != cur.Phone {
		holder, err := in.repo.FindIntakeHolder(ctx, in.repo.pool, phone, p.ID)
		if err != nil {
			in.log.Error("duplicate check failed", zap.Error(err))
			emit(errEvent(sseCodeSaveFailed))
			return
		}
		if holder != nil {
			emit(reuploadPhoneTaken(phone, holder))
			return
		}
		newPhone = phone
	}
	if ctx.Err() != nil {
		return
	}

	ctx = context.WithoutCancel(ctx)
	key, size, err := in.storeFile(p.Kind, p.Data)
	if err != nil {
		in.log.Error("could not store the resume file", zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	b := clean.Basics
	f := ReuploadFields{
		Name: b.Name, Phone: newPhone, Email: b.Email, BaseCity: b.BaseCity, ExpectedSalary: b.ExpectedSalary,
		Years: b.YearsOfExperience, Age: b.Age, ResumeText: clean.CleanedText, FileKey: key, FileName: p.SafeName, FileSize: size,
		Education: clean.Education, Structure: clean.Structure,
	}
	var replaced *ReplacedResume
	var name string
	queued := false
	err = in.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := in.repo.LockForAnalysis(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		if replaced, err = in.repo.ApplyReupload(ctx, tx, p.ID, f); err != nil {
			return err
		}
		name = row.Name
		if b.Name != "" {
			name = b.Name
		}
		if row.Scope == ScopePool {
			err = in.repo.ClearAnalysis(ctx, tx, p.ID) // nothing to match a pool candidate against
		} else if err = in.repo.EnqueueAnalysis(ctx, tx, p.ID); err == nil {
			queued = true
		}
		if err != nil {
			return err
		}
		return in.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: p.ID, Type: EventNote, Operator: &p.Actor.ID,
			Content: "由 " + p.Actor.Name + " 重新上传简历 · 清洗大师完成（分析大师后台重新评分中）"})
	})
	if err != nil {
		in.dropFile(key)
		switch {
		case errors.Is(err, ErrCandidateNotFound):
			emit(errEvent(sseCodeNotFound))
		case errors.Is(err, errPhoneUnique):
			if holder, herr := in.repo.FindIntakeHolder(ctx, in.repo.pool, phone, p.ID); herr == nil && holder != nil {
				emit(reuploadPhoneTaken(phone, holder))
			} else {
				emit(errEvent(sseCodeSaveFailed))
			}
		default:
			in.log.Error("could not save a re-uploaded resume", zap.Int("candidate", p.ID), zap.Error(err))
			emit(errEvent(sseCodeSaveFailed))
		}
		return
	}
	if replaced != nil {
		in.dropFile(replaced.OldFileKey)
	}
	if queued {
		in.svc.wakeWorker()
	}
	status := AnalysisNone
	if queued {
		status = AnalysisAnalyzing
	}
	emit(evt("saved", "candidate_id", p.ID, "name", name, "analysis_status", status, "msg", "简历已更新，分析大师正在后台重新评分与结构化…"))
	emit(evt("done", "msg", "简历更新完成，分析在后台进行"))
}

// reuploadPhoneTaken is the error event of a new resume whose phone number another candidate holds; like the
// duplicate event of an upload it names the holder only to somebody who may see it.
func reuploadPhoneTaken(phone string, h *IntakeHolder) Event {
	e := errEvent(sseCodePhoneTaken)
	if h.InScope {
		e["msg"] = fmt.Sprintf("新简历手机号 %s 已被候选人 %s（ID=%d）占用", phone, h.Name, h.ID)
		e["existing_candidate_id"] = h.ID
		e["existing_name"] = h.Name
	} else {
		e["msg"] = "新简历手机号已被占用"
	}
	return e
}

// ---------------------------------------------------------------- rescoring and parsing, streamed

// PrepareRescore checks what must hold before a rescore stream opens: the candidate is there for the requester, is
// not being analysed (the analysis in flight owns the results), and has a resume text.
func (in *Intake) PrepareRescore(ctx context.Context, id int) (*analysisRow, error) {
	row, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, id)
	if err != nil {
		return nil, err
	}
	if row.Status == AnalysisAnalyzing {
		return nil, ErrAnalysisInProgress
	}
	if strings.TrimSpace(row.ResumeText) == "" {
		return nil, ErrResumeTextRequired
	}
	return row, nil
}

// PrepareParse is PrepareRescore for the structure parser, which may run while an analysis does (it writes
// the experience only).
func (in *Intake) PrepareParse(ctx context.Context, id int) (*analysisRow, error) {
	row, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(row.ResumeText) == "" {
		return nil, ErrResumeTextRequired
	}
	return row, nil
}

// savedElsewhere says why a result could not be written: the candidate is gone, or something else started
// an analysis since (a re-upload, a retry).
func (in *Intake) savedElsewhere(ctx context.Context, id int) Event {
	if _, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, id); err != nil {
		return errEvent(sseCodeNotFound)
	}
	return errEvent(sseCodeInProgress)
}

// RunRescore scores a candidate again (rims' rescore-stream, fixed as decided): the analysis master runs on the
// stored resume against the vacancy, and only a good result is written, with the must-have verdict and the
// skills; a failure sends an error event and leaves what was there. The write applies only if the candidate is
// still what the stream started from.
func (in *Intake) RunRescore(ctx context.Context, row *analysisRow, emit Emit) {
	emit(evt("open", "candidate_id", row.ID, "candidate_name", row.Name))
	emit(evt("init", "msg", "准备评估上下文..."))
	analysis, err := in.ai.Analyze(ctx, AnalyzeInput{CleanedText: row.ResumeText, JD: row.JD, JobTitle: row.JobTitle}, AnalyzeProgress{
		Calling:  func(model string) { emit(callingEvent(model)) },
		Delta:    func(text string, total int) { emit(evt("delta", "text", text, "total_len", total)) },
		Retrying: func() { emit(retryingEvent()) },
		Parsing:  func(n int) { emit(parsingEvent(n)) },
	})
	if err != nil {
		if !cancelled(ctx, err) {
			in.log.Warn("rescore failed", zap.Int("candidate", row.ID), zap.Error(err))
			emit(errEvent(failureCode(err)))
		}
		return
	}
	emit(evt("done", "result", analysis))
	ctx = context.WithoutCancel(ctx)
	applied, err := in.repo.SaveAnalysis(ctx, row.ID, row.Generation, analysis, false)
	switch {
	case err != nil:
		in.log.Error("could not save a rescore", zap.Int("candidate", row.ID), zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
	case !applied:
		emit(in.savedElsewhere(ctx, row.ID))
	default:
		emit(evt("saved", "total_score", analysis.Score.TotalScore, "msg", "评分已写入数据库"))
	}
}

// RunParse reads the work and project experience off the stored resume (rims' parse-structure-stream). Only a
// good result is written, and only the experience; a failure no longer empties what was there.
func (in *Intake) RunParse(ctx context.Context, row *analysisRow, emit Emit) {
	emit(evt("open", "candidate_id", row.ID, "candidate_name", row.Name))
	emit(evt("init", "msg", "准备简历结构化上下文..."))
	st, err := in.ai.ParseStructure(ctx, row.ResumeText, ParseProgress{
		Calling:  func(model string) { emit(callingEvent(model)) },
		Delta:    func(text string, total int) { emit(evt("delta", "text", text, "total_len", total)) },
		Retrying: func() { emit(retryingEvent()) },
		Parsing:  func(n int) { emit(parsingEvent(n)) },
	})
	if err != nil {
		if !cancelled(ctx, err) {
			in.log.Warn("structure parse failed", zap.Int("candidate", row.ID), zap.Error(err))
			emit(errEvent(failureCode(err)))
		}
		return
	}
	emit(evt("done", "result", Event{"work_experience": st.Work, "project_experience": st.Projects}))
	ctx = context.WithoutCancel(ctx)
	applied, err := in.repo.SaveStructureOnly(ctx, row.ID, row.Generation, st)
	switch {
	case err != nil:
		in.log.Error("could not save a parsed structure", zap.Int("candidate", row.ID), zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
	case !applied:
		emit(in.savedElsewhere(ctx, row.ID))
	default:
		emit(evt("saved", "work_count", len(st.Work), "project_count", len(st.Projects), "msg", "结构化数据已写入数据库"))
	}
}

func callingEvent(model string) Event {
	return evt("calling", "model", model, "msg", "正在连接 AI 服务 · 模型 "+model+" ...")
}

func retryingEvent() Event {
	return evt("retrying", "msg", "首次返回空骨架，正在升温重试...")
}

func parsingEvent(chars int) Event {
	return evt("parsing", "msg", fmt.Sprintf("流式输出完成（%d 字符），正在解析 JSON ...", chars))
}

// ---------------------------------------------------------------- queueing an analysis by hand

// Reanalyze puts a candidate back in the analysis queue (the retry of a failed analysis, or the first analysis of
// a candidate entered by hand). One that is already being analysed is left as it is: asking twice does one
// analysis. It returns the candidate as it is then.
func (in *Intake) Reanalyze(ctx context.Context, id int) (*CandidateDetail, error) {
	queued := false
	err := in.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := in.repo.LockForAnalysis(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status == AnalysisAnalyzing {
			return nil
		}
		if strings.TrimSpace(row.ResumeText) == "" {
			return ErrResumeTextRequired
		}
		if err := in.repo.EnqueueAnalysis(ctx, tx, id); err != nil {
			return err
		}
		queued = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if queued {
		in.svc.wakeWorker()
	}
	return in.repo.GetCandidate(ctx, in.repo.pool, id)
}

// OpenResume opens the stored resume of a candidate for download: the file, its size and the name it was
// uploaded as. The caller closes the file.
func (in *Intake) OpenResume(ctx context.Context, id int) (f *os.File, size int64, name string, err error) {
	rf, err := in.repo.GetResumeFile(ctx, id)
	if err != nil {
		return nil, 0, "", err
	}
	f, err = in.store.Open(rf.Key)
	if err != nil {
		return nil, 0, "", ErrResumeFileNotFound
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, "", ErrResumeFileNotFound
	}
	return f, st.Size(), rf.Name, nil
}
