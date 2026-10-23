package recruit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// archiveHandler parses the requests of the historical resume library and answers its errors. The audit trail gets
// the batch, the counts and the retention of what happened, never a record, a phone number or a name.
type archiveHandler struct{ svc *ArchiveService }

// retentionField reads the retention_days field of an import: absent or blank is the default (three years), 0 is
// for good, 1..3650 is that many days.
func retentionField(c *gin.Context) (*int, error) {
	raw := formValue(c, "retention_days")
	if raw == "" {
		d := DefaultArchiveRetentionDays
		return &d, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, ErrArchiveRetentionInvalid
	}
	if n == ArchiveKeepForGood {
		return nil, nil
	}
	return &n, nil
}

// Import handles POST /api/resume-archive/import (multipart: file, retention_days).
func (h *archiveHandler) Import(c *gin.Context) {
	defer cleanupForm(c)
	if !parseUpload(c, ArchiveMaxFileBytes>>20) {
		return
	}
	retention, err := retentionField(c)
	if err != nil {
		failArchive(c, err)
		return
	}
	name, data, err := archiveFile(c)
	if err != nil {
		failArchive(c, err)
		return
	}
	res, err := h.svc.Import(c.Request.Context(), actor(c), name, data, retention)
	if err != nil {
		failArchive(c, err)
		return
	}
	audit.SetSummary(c, fmt.Sprintf("导入历史简历库：%d 条记录", res.Imported))
	audit.Detail(c, "batch_id", res.BatchID)
	audit.Detail(c, "file_name", res.Filename)
	audit.Detail(c, "imported", res.Imported)
	audit.Detail(c, "skipped_no_phone", res.SkippedNoPhone)
	audit.Detail(c, "purged_batches", res.PurgedBatches)
	if retention != nil {
		audit.Detail(c, "retention_days", *retention)
	}
	response.Created(c, res)
}

// archiveFile reads the "file" part of the import form.
func archiveFile(c *gin.Context) (name string, data []byte, err error) {
	if c.Request.MultipartForm == nil || len(c.Request.MultipartForm.File["file"]) == 0 {
		return "", nil, ErrArchiveFileRequired
	}
	fh := c.Request.MultipartForm.File["file"][0]
	data, err = readPart(fh, ArchiveMaxFileBytes)
	if err != nil {
		return "", nil, apperrors.BodyInvalid
	}
	return fh.Filename, data, nil
}

// List handles GET /api/resume-archive.
func (h *archiveHandler) List(c *gin.Context) {
	f := &ArchiveFilter{Page: 1, Query: c.Query("q"), BatchID: c.Query("batch_id"), SourceSheet: c.Query("source_sheet")}
	for _, in := range []struct {
		name string
		dst  *int
	}{{"page", &f.Page}, {"page_size", &f.PageSize}} {
		n, set, ok := queryInt(c, in.name)
		if !ok {
			return
		}
		if set {
			*in.dst = n
		}
	}
	page, err := h.svc.List(c.Request.Context(), f)
	if err != nil {
		failArchive(c, err)
		return
	}
	response.OK(c, page)
}

// Stats handles GET /api/resume-archive/stats.
func (h *archiveHandler) Stats(c *gin.Context) {
	st, err := h.svc.Stats(c.Request.Context())
	if err != nil {
		failArchive(c, err)
		return
	}
	response.OK(c, st)
}

// UpdateBatch handles PUT /api/resume-archive/batches/:id.
func (h *archiveHandler) UpdateBatch(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	var req ArchiveBatchEdit
	if !bind(c, &req) {
		return
	}
	b, err := h.svc.Update(c.Request.Context(), id, &req)
	if err != nil {
		failArchive(c, err)
		return
	}
	audit.SetSummary(c, "修改历史简历库批次")
	audit.Detail(c, "batch_id", b.ID)
	audit.Detail(c, "public_field_count", len(b.PublicFields))
	if req.RetentionDays.Set {
		audit.Detail(c, "retention_set", true)
	}
	response.OK(c, b)
}

// DeleteBatch handles DELETE /api/resume-archive/batches/:id.
func (h *archiveHandler) DeleteBatch(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	b, rows, err := h.svc.DeleteBatch(c.Request.Context(), id)
	if err != nil {
		failArchive(c, err)
		return
	}
	audit.SetSummary(c, fmt.Sprintf("删除历史简历库批次：%d 条记录", rows))
	audit.Detail(c, "batch_id", b.ID)
	audit.Detail(c, "file_name", b.Filename)
	audit.Detail(c, "deleted_rows", rows)
	response.OK(c, gin.H{"deleted": rows, "batch_id": b.ID})
}

// PurgeExpired handles POST /api/resume-archive/purge-expired.
func (h *archiveHandler) PurgeExpired(c *gin.Context) {
	batches, rows, err := h.svc.PurgeExpired(c.Request.Context())
	if err != nil {
		failArchive(c, err)
		return
	}
	audit.SetSummary(c, fmt.Sprintf("清理历史简历库过期批次：%d 个批次，%d 条记录", batches, rows))
	audit.Detail(c, "deleted_batches", batches)
	audit.Detail(c, "deleted_rows", rows)
	response.OK(c, gin.H{"deleted_batches": batches, "deleted_rows": rows})
}
