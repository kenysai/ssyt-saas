package recruit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// FileStore is where resume files are kept (*storage.Storage).
type FileStore interface {
	Save(namespace, ext string, r io.Reader) (key string, size int64, err error)
	Open(key string) (*os.File, error)
	Delete(key string) error
}

// resumeNamespace is the storage directory of resume files; the file's own name is random.
const resumeNamespace = "resumes"

// Intake turns an uploaded resume into a candidate: it reads the file, has the AI clean it, checks the phone
// number against the live candidates and the historical library, stores the file and the candidate, and leaves
// the analysis to the queue. The same steps serve the single upload, the re-upload and the batch import.
type Intake struct {
	svc     *Service
	repo    *Repository
	ai      *AI
	store   FileStore
	extract *resumetext.Extractor
	log     *zap.Logger
}

// NewIntake creates the intake. The service gets the file store too, so that deleting a candidate for good
// removes its resume file.
func NewIntake(svc *Service, ai *AI, store FileStore, extract *resumetext.Extractor, log *zap.Logger) *Intake {
	if log == nil {
		log = zap.NewNop()
	}
	if extract == nil {
		extract = resumetext.Default()
	}
	svc.files = store
	return &Intake{svc: svc, repo: svc.repo, ai: ai, store: store, extract: extract, log: log}
}

// AI gives the AI side (for the worker and the settings).
func (in *Intake) AI() *AI { return in.ai }

// kindExtension is the extension a stored file gets, from what it really is (never from its name).
func kindExtension(k resumetext.Kind) string {
	switch k {
	case resumetext.KindJPEG:
		return ".jpg"
	case "":
		return ""
	}
	return "." + string(k)
}

// ---------------------------------------------------------------- reading the file

// visionModel is the model that reads scanned resumes: the one set in the AI settings, else the environment's
// AI_MODEL; "" when the path is off (no AI at all, or no model name anywhere).
func (in *Intake) visionModel(ctx context.Context) string {
	if !in.ai.Configured() {
		return ""
	}
	cfg, err := in.ai.settings.Config(ctx)
	if err != nil {
		in.log.Error("read AI settings for the vision model", zap.Error(err))
		return ""
	}
	if cfg.VisionModel != "" {
		return cfg.VisionModel
	}
	return in.ai.envModel
}

// transcribe has the vision model read the pictures of a resume.
func (in *Intake) transcribe(ctx context.Context, model string, imgs []aiclient.Image, emit Emit) (string, string) {
	emit(evt("vision", "msg", "文件没有文字层，正在用视觉模型识别页面图片..."))
	text, err := TranscribeResumeImages(ctx, in.ai.client, model, imgs)
	if err != nil {
		if cancelled(ctx, err) {
			return "", ""
		}
		in.log.Warn("vision transcription failed", zap.Error(err))
		return "", sseCodeUnreadable
	}
	return text, ""
}

// readResume extracts the text of an uploaded file. The code is "" on success (the text may still be shorter
// than a resume: the caller says so) and otherwise the RECRUIT_* code to report; a cancelled context gives
// neither text nor code. A file with no text layer (a scan, a picture) goes to the vision model (the AI settings'
// or else the environment's), and is refused when there is none.
func (in *Intake) readResume(ctx context.Context, kind resumetext.Kind, data []byte, emit Emit) (text, code string) {
	vision := in.visionModel(ctx)
	if kind.IsImage() {
		if vision == "" {
			return "", sseCodeUnreadable
		}
		return in.transcribe(ctx, vision, ImageFromFile(kind, data), emit)
	}
	text, err := in.extract.Extract(ctx, kind, data)
	switch {
	case err == nil:
	case errors.Is(err, resumetext.ErrDocConversion):
		return "", sseCodeDocConversion
	case ctx.Err() != nil:
		return "", ""
	case errors.Is(err, resumetext.ErrUnreadable):
		text = ""
	default:
		in.log.Warn("resume extraction failed", zap.String("kind", string(kind)), zap.Error(err))
		text = ""
	}
	if resumetext.RuneLen(text) >= resumetext.MinTextRunes {
		return text, ""
	}
	if kind == resumetext.KindPDF && vision != "" {
		pages, perr := in.extract.RenderPDFPages(ctx, data, resumetext.MaxVisionPages)
		if perr == nil {
			return in.transcribe(ctx, vision, ImagesFromPages(pages), emit)
		}
		if ctx.Err() != nil {
			return "", ""
		}
		in.log.Warn("could not render the pdf for the vision model", zap.Error(perr))
	}
	if text == "" {
		return "", sseCodeUnreadable
	}
	return text, ""
}

// ---------------------------------------------------------------- the single upload

// UploadInput is what the upload endpoints read from the form.
type UploadInput struct {
	Actor            Actor
	Filename         string // as sent
	Data             []byte
	JobID            *int
	Source           string
	ForceArchive     bool
	ToPool           bool
	ReserveReason    string
	ReserveDirection string
}

// UploadPlan is an upload that passed the checks that come before the stream opens.
type UploadPlan struct {
	UploadInput
	Kind     resumetext.Kind
	SafeName string // the file's name, sanitised
	JobTitle string
}

// detectFile decides what the file is by its content; the errors are the answers of the endpoints.
// Pictures are taken only when vision says a vision model is set.
func detectFile(name string, data []byte, vision bool) (resumetext.Kind, error) {
	if len(data) > resumetext.MaxFileBytes {
		return "", &FileTooLargeError{MaxMB: resumetext.MaxFileBytes >> 20}
	}
	kind, err := resumetext.DetectBytes(name, data)
	switch {
	case errors.Is(err, resumetext.ErrImageTooLarge):
		return "", &FileTooLargeError{MaxMB: resumetext.MaxImageBytes >> 20}
	case err != nil:
		return "", &FileTypeError{Vision: vision}
	}
	if kind.IsImage() && !vision {
		return "", &FileTypeError{}
	}
	return kind, nil
}

// checkPoolFields validates the reserve fields that come with a pool upload.
func checkPoolFields(reason, direction string) error {
	if textRunes(reason) > maxPoolReasonLen {
		return tooLong("reserve_reason", maxPoolReasonLen, "储备原因不能超过 64 个字符")
	}
	if textRunes(direction) > maxPoolDirectionLen {
		return tooLong("reserve_direction", maxPoolDirectionLen, "储备方向不能超过 32 个字符")
	}
	return nil
}

// PrepareUpload runs the checks that must come before the stream opens (a failure is a plain JSON error).
func (in *Intake) PrepareUpload(ctx context.Context, u UploadInput) (*UploadPlan, error) {
	u.Source = strings.TrimSpace(u.Source)
	u.ReserveReason, u.ReserveDirection = strings.TrimSpace(u.ReserveReason), strings.TrimSpace(u.ReserveDirection)
	if !u.ToPool && u.JobID == nil {
		return nil, ErrJobOrPoolRequired
	}
	if len(u.Data) == 0 {
		return nil, ErrFileRequired
	}
	kind, err := detectFile(u.Filename, u.Data, in.visionModel(ctx) != "")
	if err != nil {
		return nil, err
	}
	if textRunes(u.Source) > maxSourceLen {
		return nil, tooLong("source", maxSourceLen, "渠道来源不能超过 32 个字符")
	}
	if u.ToPool {
		if err := checkPoolFields(u.ReserveReason, u.ReserveDirection); err != nil {
			return nil, err
		}
	}
	plan := &UploadPlan{UploadInput: u, Kind: kind, SafeName: resumetext.SanitizeFilename(u.Filename)}
	if !u.ToPool {
		title, _, err := in.repo.JobTitleAndTeam(ctx, in.repo.pool, *u.JobID)
		if errors.Is(err, ErrJobNotFound) {
			return nil, invalid("job_id", "职位不存在")
		}
		if err != nil {
			return nil, err
		}
		plan.JobTitle = title
	} else {
		plan.JobID = nil
	}
	return plan, nil
}

// stem is a file name without its extension.
func stem(name string) string {
	s := strings.TrimSuffix(name, path.Ext(name))
	if s == "" {
		s = name
	}
	return s
}

// resolvePhone is the number to store: the cleaning master's if it is a usable one, else the first mobile number
// the text shows (the fallback for a cleaning that failed or did not find it), else the placeholder.
func resolvePhone(aiPhone, rawText string) string {
	if p, ok := storedPhone(aiPhone); ok && !IsPlaceholderPhone(p) {
		return p
	}
	if p := ExtractMobileFromText(rawText); p != "" {
		return p
	}
	return PlaceholderPhone
}

// intakeFields turns the cleaning master's result into the columns of a new candidate.
func intakeFields(c CleanResult, filename, source string) NewIntakeCandidate {
	b := c.Basics
	n := NewIntakeCandidate{
		Name: b.Name, Email: nullable(b.Email), BaseCity: b.BaseCity, Source: source, ExpectedSalary: b.ExpectedSalary,
		Years: zeroAsNil(b.YearsOfExperience), Age: zeroAsNil(b.Age), ResumeText: c.CleanedText,
		Education: c.Education, Structure: c.Structure,
	}
	if n.Name == "" {
		n.Name = cut(stem(filename), maxNameRunes)
	}
	if n.BaseCity == "" {
		n.BaseCity = defaultCity
	}
	if n.Source == "" {
		n.Source = b.Source
	}
	if n.Source == "" {
		n.Source = defaultSource
	}
	return n
}

// defaultSource is the channel of a resume whose uploader and whose text name none (rims' default).
const defaultSource = "BOSS直聘"

// storeFile keeps the uploaded file; the caller deletes it again if the candidate is not saved.
func (in *Intake) storeFile(kind resumetext.Kind, data []byte) (key string, size int64, err error) {
	return in.store.Save(resumeNamespace, kindExtension(kind), bytes.NewReader(data))
}

// dropFile removes a stored file that no candidate references (best effort; a leftover is only wasted space).
func (in *Intake) dropFile(key string) {
	if key == "" {
		return
	}
	if err := in.store.Delete(key); err != nil {
		in.log.Warn("could not delete a resume file", zap.String("key", key), zap.Error(err))
	}
}

func previewOf(text string) string { return truncateRunes(text, 200) }

// phoneTakenEvent is the stream event for a phone number that a live candidate holds. When the holder is
// outside the requester's owner scope nothing about it is revealed (the four existing_* fields are null and the
// message is the generic one); the archive records are no candidate's, so they go either way.
func phoneTakenEvent(phone string, h *IntakeHolder, archive []ArchiveRecord) Event {
	e := Event{"stage": "dedup_error", "code": sseCodePhoneTaken, "archive_records": archive,
		"existing_candidate_id": nil, "existing_name": nil, "existing_scope": nil, "existing_reserve_reason": nil, "existing_reserved_at": nil}
	if !h.InScope {
		e["msg"] = "该手机号已被占用"
		return e
	}
	e["msg"] = fmt.Sprintf("手机号 %s 已被候选人 %s（ID=%d）占用", phone, h.Name, h.ID)
	e["existing_candidate_id"] = h.ID
	e["existing_name"] = h.Name
	e["existing_scope"] = h.Scope
	e["existing_reserve_reason"] = h.ReserveReason
	e["existing_reserved_at"] = h.ReservedAt
	return e
}

func archiveHitEvent(phone string, hits []ArchiveRecord) Event {
	return evt("archive_hit", "phone", phone, "records", hits, "msg", fmt.Sprintf("该候选人在历史简历库中有 %d 条记录，请确认后再入库。", len(hits)))
}

// RunUpload is the upload-stream pipeline after the stream has opened: it reports every step as an event and
// ends with saved + done, or with one of the terminal events (error, archive_hit, dedup_error) and nothing
// stored. A client that goes away before the candidate is saved stops the pipeline and nothing is saved.
func (in *Intake) RunUpload(ctx context.Context, p *UploadPlan, emit Emit) {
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

	// The historical library is looked at before the (costly) cleaning, with the number a regular expression finds
	// in the text; the number the cleaning master reports is checked again afterwards.
	prePhone := ""
	if !p.ForceArchive {
		if prePhone = ExtractMobileFromText(text); prePhone != "" {
			hits, err := in.repo.FindArchiveHits(ctx, in.repo.pool, prePhone)
			if err != nil {
				in.log.Error("archive pre-check failed", zap.Error(err))
				emit(errEvent(sseCodeSaveFailed))
				return
			}
			if len(hits) > 0 {
				emit(archiveHitEvent(prePhone, hits))
				return
			}
		}
	}

	clean := in.ai.Clean(ctx, text, emit)
	if clean.Canceled || ctx.Err() != nil {
		return
	}
	phone := resolvePhone(clean.Basics.Phone, text)

	if !IsPlaceholderPhone(phone) {
		holder, err := in.repo.FindIntakeHolder(ctx, in.repo.pool, phone, 0)
		if err != nil {
			in.log.Error("duplicate check failed", zap.Error(err))
			emit(errEvent(sseCodeSaveFailed))
			return
		}
		if holder != nil {
			archive, _ := in.repo.FindArchiveHits(ctx, in.repo.pool, phone)
			emit(phoneTakenEvent(phone, holder, archive))
			return
		}
		if !p.ForceArchive && phone != prePhone {
			hits, err := in.repo.FindArchiveHits(ctx, in.repo.pool, phone)
			if err != nil {
				in.log.Error("archive check failed", zap.Error(err))
				emit(errEvent(sseCodeSaveFailed))
				return
			}
			if len(hits) > 0 {
				emit(archiveHitEvent(phone, hits))
				return
			}
		}
	}
	if ctx.Err() != nil {
		return
	}

	// From here the candidate is saved whatever the client does: the steps left only touch our own data.
	ctx = context.WithoutCancel(ctx)
	in.saveUpload(ctx, p, clean, phone, text, emit)
}

// saveUpload stores the file and the candidate and reports saved + done.
func (in *Intake) saveUpload(ctx context.Context, p *UploadPlan, clean CleanResult, phone, rawText string, emit Emit) {
	if !p.ToPool {
		if ok, err := in.repo.JobExists(ctx, in.repo.pool, *p.JobID); err != nil {
			in.log.Error("job check failed", zap.Error(err))
			emit(errEvent(sseCodeSaveFailed))
			return
		} else if !ok {
			emit(errEvent(sseCodeJobNotFound))
			return
		}
	}
	key, size, err := in.storeFile(p.Kind, p.Data)
	if err != nil {
		in.log.Error("could not store the resume file", zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	n := intakeFields(clean, p.SafeName, p.Source)
	n.Phone, n.JobID = phone, p.JobID
	n.FileKey, n.FileName, n.FileSize = key, p.SafeName, size
	n.CreatedBy = p.Actor.ID
	var content string
	if p.ToPool {
		n.ToPool, n.Analysis = true, AnalysisNone
		n.ReserveReason, n.ReserveDirection = nullable(p.ReserveReason), nullable(p.ReserveDirection)
		why := p.ReserveReason
		if why == "" {
			why = "未填写"
		}
		content = "由 " + p.Actor.Name + " 上传简历 · 清洗大师入库 · 直接存入储备人才库（原因：" + why + "）"
	} else {
		n.Analysis = AnalysisAnalyzing
		content = "由 " + p.Actor.Name + " 上传简历 · 清洗大师入库（分析大师后台分析中）"
	}

	var id int
	err = in.repo.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		if id, err = in.repo.InsertIntakeCandidate(ctx, tx, n); err != nil {
			return err
		}
		return in.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: id, Type: EventCreated, Content: content, Operator: &p.Actor.ID})
	})
	if err != nil {
		in.dropFile(key)
		if errors.Is(err, errPhoneUnique) {
			// somebody saved the same number between the check and now: the same answer as a duplicate found
			// by the check
			if holder, herr := in.repo.FindIntakeHolder(ctx, in.repo.pool, phone, 0); herr == nil && holder != nil {
				archive, _ := in.repo.FindArchiveHits(ctx, in.repo.pool, phone)
				emit(phoneTakenEvent(phone, holder, archive))
				return
			}
		}
		in.log.Error("could not save the uploaded candidate", zap.Error(err))
		emit(errEvent(sseCodeSaveFailed))
		return
	}
	in.svc.wakeWorker()

	trash, err := in.repo.FindTrashDuplicate(ctx, in.repo.pool, phone, id)
	if err != nil {
		in.log.Warn("trash duplicate lookup failed", zap.Error(err))
	}
	scope, msg, done := ScopePipeline, "候选人已入库，分析大师正在后台分析评分与结构化…", "上传完成，分析在后台进行"
	if p.ToPool {
		scope, msg, done = ScopePool, "已存入储备人才库；匹配分将在「激活到岗位」时按该岗位 JD 生成", "已存入储备人才库"
	}
	emit(evt("saved", "candidate_id", id, "name", n.Name, "phone", phone, "total_score", 0,
		"analysis_status", n.Analysis, "scope", scope, "msg", msg, "trash_duplicate", trash))
	emit(evt("done", "msg", done))
}

// ---------------------------------------------------------------- hooks of the service

// SetWake sets what is called after something was put in the analysis queue (the worker's Wake).
func (s *Service) SetWake(wake func()) { s.wake = wake }

func (s *Service) wakeWorker() {
	if s.wake != nil {
		s.wake()
	}
}

// deleteResumeFile removes the stored file of a candidate that is gone for good. It runs after the commit, so a
// failure only leaves a file nobody refers to (logged), never a candidate without its file.
func (s *Service) deleteResumeFile(key string) {
	if key == "" || s.files == nil {
		return
	}
	if err := s.files.Delete(key); err != nil {
		zap.L().Warn("could not delete the resume file of a purged candidate", zap.String("key", key), zap.Error(err))
	}
}
