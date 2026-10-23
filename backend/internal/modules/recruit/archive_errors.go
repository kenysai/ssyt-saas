package recruit

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// The errors of the historical resume library (M5). Stable RECRUIT_* codes that the frontend words in
// recruit.message.*; the Chinese message is the fallback. They join errorSpecs in init() like the pool's. Those that
// carry details are detailedError values (offer_errors.go): the details are documented next to each.
var (
	ErrArchiveFileRequired     = errors.New("请选择要导入的文件")
	ErrArchiveFileType         = errors.New("仅支持 .xlsx 或 .csv 文件")
	ErrArchiveEmpty            = errors.New("未解析到任何有效手机号记录，请检查文件格式（需含「电话」「姓名」列）")
	ErrArchiveParseFailed      = errors.New("文件解析失败，请确认文件没有损坏")
	ErrArchiveEncoding         = errors.New("CSV 文件编码无法识别，请另存为 UTF-8")
	ErrArchiveTooManyRows      = errors.New("一次最多导入 50000 行")
	ErrArchiveTooManyColumns   = errors.New("文件的列数超过上限（60 列）")
	ErrArchiveDuplicateFile    = errors.New("该文件已经导入过")
	ErrArchiveBatchNotFound    = errors.New("导入批次不存在")
	ErrArchiveBatchExpired     = errors.New("该批次已过期，不能修改，只能删除")
	ErrArchiveFieldUnknown     = errors.New("公开列必须是该批文件里出现过的表头")
	ErrArchiveRetentionInvalid = errors.New("保留天数必须在 1 到 3650 之间")
)

var archiveErrorSpecs = map[error]errorSpec{
	ErrArchiveFileRequired:     {http.StatusBadRequest, "RECRUIT_ARCHIVE_FILE_REQUIRED"},
	ErrArchiveFileType:         {http.StatusBadRequest, "RECRUIT_ARCHIVE_FILE_TYPE"},
	ErrArchiveEmpty:            {http.StatusBadRequest, "RECRUIT_ARCHIVE_EMPTY"},
	ErrArchiveParseFailed:      {http.StatusBadRequest, "RECRUIT_ARCHIVE_PARSE_FAILED"},
	ErrArchiveEncoding:         {http.StatusBadRequest, "RECRUIT_ARCHIVE_ENCODING"},
	ErrArchiveTooManyRows:      {http.StatusBadRequest, "RECRUIT_ARCHIVE_TOO_MANY_ROWS"},    // details {max}
	ErrArchiveTooManyColumns:   {http.StatusBadRequest, "RECRUIT_ARCHIVE_TOO_MANY_COLUMNS"}, // details {max}
	ErrArchiveDuplicateFile:    {http.StatusConflict, "RECRUIT_ARCHIVE_DUPLICATE_FILE"},     // details {batch_id}
	ErrArchiveBatchNotFound:    {http.StatusNotFound, "RECRUIT_ARCHIVE_BATCH_NOT_FOUND"},
	ErrArchiveBatchExpired:     {http.StatusConflict, "RECRUIT_ARCHIVE_BATCH_EXPIRED"},
	ErrArchiveFieldUnknown:     {http.StatusBadRequest, "RECRUIT_ARCHIVE_FIELD_UNKNOWN"}, // details {field}
	ErrArchiveRetentionInvalid: {http.StatusBadRequest, "RECRUIT_ARCHIVE_RETENTION_INVALID"},
}

func init() {
	for err, spec := range archiveErrorSpecs {
		if _, dup := errorSpecs[err]; dup {
			panic("recruit: error registered twice: " + err.Error())
		}
		errorSpecs[err] = spec
	}
}

func archiveTooManyRows(max int) error {
	return &detailedError{Err: ErrArchiveTooManyRows, Message: fmt.Sprintf("一次最多导入 %d 行", max), Details: map[string]any{"max": max}}
}

func archiveTooManyColumns(max int) error {
	return &detailedError{Err: ErrArchiveTooManyColumns, Message: fmt.Sprintf("文件的列数超过上限（%d 列）", max), Details: map[string]any{"max": max}}
}

func archiveDuplicateFile(batchID string) error {
	return &detailedError{Err: ErrArchiveDuplicateFile, Message: ErrArchiveDuplicateFile.Error(), Details: map[string]any{"batch_id": batchID}}
}

func archiveFieldUnknown(field string) error {
	return &detailedError{Err: ErrArchiveFieldUnknown, Message: ErrArchiveFieldUnknown.Error(), Details: map[string]any{"field": field}}
}

// failArchive answers the errors of the library: one with details of its own with them, a file that is too big
// like the other uploads (413), everything else like fail (so a database or other internal error is logged and
// never reaches the client).
func failArchive(c *gin.Context, err error) {
	var de *detailedError
	if errors.As(err, &de) {
		if spec, ok := errorSpecs[de.Err]; ok {
			response.Fail(c, spec.status, spec.code, de.Message, de.Details)
			return
		}
	}
	failIntake(c, err)
}
