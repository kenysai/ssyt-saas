package recruit

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/dgt-saas/backend/internal/pkg/sse"
	"github.com/gin-gonic/gin"
)

// WithIntake adds the resume intake (uploads, the AI steps, batch import, AI settings) to the handler. Without
// it those routes are not registered.
func (h *Handler) WithIntake(in *Intake) *Handler {
	h.intake = in
	return h
}

// WithModels adds the model list of the AI settings page (GET /api/recruit/ai-models).
func (h *Handler) WithModels(m *ModelCatalog) *Handler {
	h.models = m
	return h
}

// registerIntakeRoutes adds the intake routes next to the others; the candidate ones carry the recruitment scope
// like every candidate route.
func (h *Handler) registerIntakeRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	if h.intake == nil {
		return
	}
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	settings := rbac.RequireDBPermission("recruit:settings")
	scope := rbac.InjectRecruitScope()

	// An upload may take longer to arrive than the server's 10 seconds, and a stream longer to finish than its 2
	// minutes: these routes set their own deadlines (a stream's frames each get one more, see sse.Open).
	oneFile := middleware.UploadLimits{
		MaxBytes: resumetext.MaxFileBytes + resumetext.BodySlack, ReadTimeout: 5 * time.Minute, WriteTimeout: 10 * time.Minute,
		TooLarge: func(c *gin.Context) { failIntake(c, &FileTooLargeError{MaxMB: resumetext.MaxFileBytes >> 20}) },
	}.Handler()
	batch := middleware.UploadLimits{
		MaxBytes: resumetext.MaxBatchBytes + resumetext.BodySlack, ReadTimeout: 10 * time.Minute, WriteTimeout: 5 * time.Minute,
		TooLarge: func(c *gin.Context) { failIntake(c, &FileTooLargeError{MaxMB: resumetext.MaxBatchBytes >> 20}) },
	}.Handler()

	cands := r.Group("/candidates", scope)
	{
		cands.POST("/upload-stream", edit, oneFile, h.UploadStream)
		cands.POST("/:id/upload-resume-stream", edit, oneFile, h.ReuploadStream)
		cands.POST("/:id/rescore-stream", edit, h.RescoreStream)
		cands.POST("/:id/parse-structure-stream", edit, h.ParseStructureStream)
		cands.POST("/:id/reanalyze", edit, h.Reanalyze)
		cands.GET("/:id/resume-file", view, h.DownloadResume)
	}
	resume := r.Group("/resume", scope)
	{
		resume.POST("/batch-upload", edit, batch, h.BatchUpload)
		resume.GET("/batch-progress/:task_id", view, h.BatchProgress)
	}
	rs := r.Group("/recruit/settings")
	{
		rs.GET("", settings, h.GetAISettings)
		rs.PUT("/:key", settings, h.PutAISetting)
		rs.DELETE("/:key", settings, h.DeleteAISetting)
	}
	if h.models != nil {
		r.GET("/recruit/ai-models", settings, h.ListAIModels)
	}
}

// ---------------------------------------------------------------- reading the form

// formValue reads a text field of the multipart form ("" when absent).
func formValue(c *gin.Context, name string) string {
	if c.Request.MultipartForm == nil {
		return ""
	}
	if v := c.Request.MultipartForm.Value[name]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

// formBool reads a boolean field; ok is false (and the 400 sent) for a value that is not one.
func formBool(c *gin.Context, name string) (v, ok bool) {
	raw := formValue(c, name)
	if raw == "" {
		return false, true
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		response.Error(c, apperrors.Param(name))
		return false, false
	}
	return b, true
}

// formJobID reads the job_id field: nil when absent or not positive.
func formJobID(c *gin.Context) (id *int, ok bool) {
	raw := formValue(c, "job_id")
	if raw == "" {
		return nil, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		response.Error(c, apperrors.Param("job_id"))
		return nil, false
	}
	if n < 1 {
		return nil, true
	}
	return &n, true
}

// parseUpload reads a multipart request into memory (what does not fit goes to temporary files, removed again
// when the handler is done) and answers the 400 / 413 itself when it cannot.
func parseUpload(c *gin.Context, bodyLimitMB int) bool {
	if err := c.Request.ParseMultipartForm(resumetext.MultipartMemory); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			failIntake(c, &FileTooLargeError{MaxMB: bodyLimitMB})
		} else {
			response.Error(c, apperrors.BodyInvalid)
		}
		return false
	}
	return true
}

func cleanupForm(c *gin.Context) {
	if c.Request.MultipartForm != nil {
		_ = c.Request.MultipartForm.RemoveAll()
	}
}

// readPart reads an uploaded file, at most the size limit plus one byte (a file over it is the too-large answer
// of the caller's detection).
func readPart(fh *multipart.FileHeader, max int) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(max)+1))
}

// uploadedFile reads the "file" part of a single-file upload.
func uploadedFile(c *gin.Context) (name string, data []byte, ok bool) {
	if !parseUpload(c, resumetext.MaxFileBytes>>20) {
		return "", nil, false
	}
	var fhs []*multipart.FileHeader
	if c.Request.MultipartForm != nil {
		fhs = c.Request.MultipartForm.File["file"]
	}
	if len(fhs) == 0 {
		failIntake(c, ErrFileRequired)
		return "", nil, false
	}
	data, err := readPart(fhs[0], resumetext.MaxFileBytes)
	if err != nil {
		response.Error(c, apperrors.BodyInvalid)
		return "", nil, false
	}
	return fhs[0].Filename, data, true
}

// openStream starts the event stream: from here the status is 200 and every end is an event.
func openStream(c *gin.Context) (*sse.Stream, Emit) {
	s := sse.Open(c)
	return s, func(e Event) { _ = s.Send(e) } // a send that fails cancels the stream's context: the pipeline stops
}

// ---------------------------------------------------------------- the stream endpoints

// UploadStream handles POST /api/candidates/upload-stream.
func (h *Handler) UploadStream(c *gin.Context) {
	defer cleanupForm(c)
	name, data, ok := uploadedFile(c)
	if !ok {
		return
	}
	jobID, ok := formJobID(c)
	if !ok {
		return
	}
	force, ok := formBool(c, "force_archive")
	if !ok {
		return
	}
	toPool, ok := formBool(c, "to_pool")
	if !ok {
		return
	}
	plan, err := h.intake.PrepareUpload(c.Request.Context(), UploadInput{
		Actor: actor(c), Filename: name, Data: data, JobID: jobID, Source: formValue(c, "source"), ForceArchive: force,
		ToPool: toPool, ReserveReason: formValue(c, "reserve_reason"), ReserveDirection: formValue(c, "reserve_direction"),
	})
	if err != nil {
		failIntake(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.intake.RunUpload(s.Context(), plan, emit)
}

// ReuploadStream handles POST /api/candidates/:id/upload-resume-stream.
func (h *Handler) ReuploadStream(c *gin.Context) {
	defer cleanupForm(c)
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	name, data, ok := uploadedFile(c)
	if !ok {
		return
	}
	plan, err := h.intake.PrepareReupload(c.Request.Context(), actor(c), id, name, data)
	if err != nil {
		failIntake(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.intake.RunReupload(s.Context(), plan, emit)
}

// RescoreStream handles POST /api/candidates/:id/rescore-stream.
func (h *Handler) RescoreStream(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	row, err := h.intake.PrepareRescore(c.Request.Context(), id)
	if err != nil {
		failIntake(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.intake.RunRescore(s.Context(), row, emit)
}

// ParseStructureStream handles POST /api/candidates/:id/parse-structure-stream.
func (h *Handler) ParseStructureStream(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	row, err := h.intake.PrepareParse(c.Request.Context(), id)
	if err != nil {
		failIntake(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.intake.RunParse(s.Context(), row, emit)
}

// Reanalyze handles POST /api/candidates/:id/reanalyze.
func (h *Handler) Reanalyze(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	d, err := h.intake.Reanalyze(c.Request.Context(), id)
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, d)
}

// DownloadResume handles GET /api/candidates/:id/resume-file: the file as it was uploaded, always as a download
// (never rendered by the browser).
func (h *Handler) DownloadResume(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	f, size, name, err := h.intake.OpenResume(c.Request.Context(), id)
	if err != nil {
		failIntake(c, err)
		return
	}
	defer f.Close()
	hd := c.Writer.Header()
	hd.Set("Content-Type", "application/octet-stream")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Disposition", resumetext.ContentDisposition(name))
	hd.Set("Content-Length", strconv.FormatInt(size, 10))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, f)
}

// ---------------------------------------------------------------- batch import

// BatchUpload handles POST /api/resume/batch-upload.
func (h *Handler) BatchUpload(c *gin.Context) {
	defer cleanupForm(c)
	if !parseUpload(c, resumetext.MaxBatchBytes>>20) {
		return
	}
	jobID, ok := formJobID(c)
	if !ok {
		return
	}
	toPool, ok := formBool(c, "to_pool")
	if !ok {
		return
	}
	var fhs []*multipart.FileHeader
	if c.Request.MultipartForm != nil {
		fhs = append(c.Request.MultipartForm.File["files"], c.Request.MultipartForm.File["files[]"]...)
	}
	owner, _ := datascope.OwnerFrom(c.Request.Context())
	in := BatchInput{Actor: actor(c), Owner: owner, JobID: jobID, ToPool: toPool,
		ReserveReason: formValue(c, "reserve_reason"), ReserveDirection: formValue(c, "reserve_direction")}
	for _, fh := range fhs {
		fh := fh
		in.Files = append(in.Files, BatchFileRef{Name: fh.Filename, Size: fh.Size, Open: func() (io.ReadCloser, error) { return fh.Open() }})
	}
	res, err := h.intake.StartBatch(c.Request.Context(), in)
	if err != nil {
		failIntake(c, err)
		return
	}
	response.Created(c, res)
}

// BatchProgress handles GET /api/resume/batch-progress/:task_id.
func (h *Handler) BatchProgress(c *gin.Context) {
	v, err := h.intake.BatchProgress(c.Request.Context(), actor(c), c.Param("task_id"))
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, v)
}

// ---------------------------------------------------------------- AI settings

// ListAIModels handles GET /api/recruit/ai-models: the models the AI gateway offers, for the settings page.
func (h *Handler) ListAIModels(c *gin.Context) {
	v, err := h.models.List(c.Request.Context())
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, v)
}

// GetAISettings handles GET /api/recruit/settings.
func (h *Handler) GetAISettings(c *gin.Context) {
	v, err := h.intake.ai.Settings().View(c.Request.Context())
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, v)
}

// PutAISetting handles PUT /api/recruit/settings/:key.
func (h *Handler) PutAISetting(c *gin.Context) {
	var body struct {
		Value string `json:"value"`
	}
	if !bind(c, &body) {
		return
	}
	v, err := h.intake.ai.Settings().Set(c.Request.Context(), c.Param("key"), body.Value, actor(c).ID)
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, v)
}

// DeleteAISetting handles DELETE /api/recruit/settings/:key: the default applies again.
func (h *Handler) DeleteAISetting(c *gin.Context) {
	v, err := h.intake.ai.Settings().Reset(c.Request.Context(), c.Param("key"))
	if err != nil {
		failIntake(c, err)
		return
	}
	response.OK(c, v)
}
