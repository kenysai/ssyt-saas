package report

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Errors of the report module (the month filters' errors are the allocation module's, which the reports share).
var (
	ErrInvalidMetric     = apperrors.Def(http.StatusBadRequest, "REPORT_METRIC_INVALID", "未知的指标")
	ErrUnknownReportType = apperrors.Def(http.StatusBadRequest, "REPORT_TYPE_INVALID", "未知的报表类型")
	ErrUnsupportedFormat = apperrors.Def(http.StatusBadRequest, "REPORT_FORMAT_UNSUPPORTED", "不支持的导出格式")
	// ErrExportNotFound is returned by ExportStore.Open for any invalid or missing file name.
	ErrExportNotFound = apperrors.Def(http.StatusNotFound, "REPORT_FILE_NOT_FOUND", "文件不存在或已过期")
)
