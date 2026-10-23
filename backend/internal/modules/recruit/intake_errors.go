package recruit

import (
	"errors"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/gin-gonic/gin"
)

// The errors of resume intake and the AI steps. Like the rest of the module they are answered with a stable
// RECRUIT_* code that the frontend words in the user's language (recruit.message.*); the Chinese message is the
// fallback. Errors that happen after an event stream has opened cannot be an HTTP status any more: they travel
// as an "error" event carrying the same kind of code (the sseCode* constants below).
var (
	ErrFileRequired       = errors.New("请至少上传一个文件")
	ErrBatchEmpty         = errors.New("所有上传的文件为空")
	ErrJobOrPoolRequired  = errors.New("请选择目标职位，或选择「暂无合适岗位 · 存入储备库」")
	ErrAnalysisInProgress = errors.New("候选人正在分析中，请等分析完成后再操作")
	ErrBatchTaskNotFound  = errors.New("任务不存在或已过期")
	ErrResumeFileNotFound = errors.New("没有可下载的简历原文件")
	ErrSettingUnknown     = errors.New("未知的设置项")
)

// Codes that only ever appear as the code of an event of a stream (or of a failed analysis / batch file).
const (
	sseCodeTextTooShort  = "RECRUIT_RESUME_TEXT_TOO_SHORT"
	sseCodeUnreadable    = "RECRUIT_RESUME_UNREADABLE"
	sseCodeDocConversion = "RECRUIT_DOC_CONVERSION_FAILED"
	sseCodeAINotConfig   = "RECRUIT_AI_NOT_CONFIGURED"
	sseCodeAICleanFailed = "RECRUIT_AI_CLEAN_FAILED"
	sseCodeAIFailed      = "RECRUIT_AI_FAILED"
	sseCodeAIEmpty       = "RECRUIT_AI_EMPTY"
	sseCodeSaveFailed    = "RECRUIT_SAVE_FAILED"
	sseCodePhoneTaken    = "RECRUIT_PHONE_TAKEN"
	sseCodeJobNotFound   = "RECRUIT_JOB_NOT_FOUND"
	sseCodeNotFound      = "RECRUIT_CANDIDATE_NOT_FOUND"
	sseCodeInProgress    = "RECRUIT_ANALYSIS_IN_PROGRESS"
	sseCodeFileUnsupport = "RECRUIT_FILE_TYPE_UNSUPPORTED"
	sseCodeFileTooLarge  = "RECRUIT_FILE_TOO_LARGE"
)

// The fallback wording of those codes (rims' Chinese where rims had a message).
var sseMessages = map[string]string{
	sseCodeTextTooShort:  "抽出文本过短（< 40 字），疑似图片型 PDF / 扫描件 / 加密格式。请改用文本可选中的 PDF/DOCX。",
	sseCodeUnreadable:    "无法从文件中读取文字，疑似扫描件、图片或损坏的文件。请改用文本可选中的 PDF/DOCX。",
	sseCodeDocConversion: "无法读取该 .doc 文件，请另存为 DOCX 或 PDF 后再上传。",
	sseCodeAINotConfig:   "未配置 AI 服务",
	sseCodeAICleanFailed: "清洗大师调用失败，将使用简历原文继续入库",
	sseCodeAIFailed:      "AI 调用失败，请稍后重试",
	sseCodeAIEmpty:       "两次尝试 AI 都返回空结果，建议稍后重试",
	sseCodeSaveFailed:    "入库失败，请稍后重试",
	sseCodeJobNotFound:   "关联职位不存在",
	sseCodeNotFound:      "候选人不存在",
	sseCodeInProgress:    "候选人正在分析中，请等分析完成后再操作",
}

func sseMessage(code string) string { return sseMessages[code] }

// FileTypeError: the file is not a PDF, DOCX, DOC or TXT (or, when the vision model is on, a picture) by its
// content or its name. details {allowed: [".pdf", ...]}; Vision says whether pictures are listed.
type FileTypeError struct{ Vision bool }

func (e *FileTypeError) Error() string {
	if e.Vision {
		return "不支持的文件类型，请上传 PDF、DOCX、DOC、TXT 或图片"
	}
	return "不支持的文件类型，请上传 PDF、DOCX、DOC 或 TXT"
}

// FileTooLargeError: one file over the limit; details {max_mb}.
type FileTooLargeError struct{ MaxMB int }

func (e *FileTooLargeError) Error() string { return "文件太大，单个文件不能超过 20 MB" }

// BatchTooManyError: more files than a batch takes; details {max}.
type BatchTooManyError struct{ Max int }

func (e *BatchTooManyError) Error() string { return "单次最多上传 100 个文件" }

// allowedExtensions is what the unsupported-type answer lists: the documents, and the pictures when a vision
// model is set.
func allowedExtensions(vision bool) []string {
	out := append([]string{}, resumetext.DocumentExtensions...)
	if vision {
		out = append(out, resumetext.ImageExtensions...)
	}
	return out
}

// intakeSpecs are the plain sentinels of this file; init adds them to the module's table (errors.go) so that the
// existing handler.fail answers them too, without that file being edited.
var intakeSpecs = map[error]errorSpec{
	ErrFileRequired:        {http.StatusBadRequest, "RECRUIT_FILE_REQUIRED"},
	ErrBatchEmpty:          {http.StatusBadRequest, "RECRUIT_BATCH_EMPTY"},
	ErrJobOrPoolRequired:   {http.StatusBadRequest, "RECRUIT_JOB_OR_POOL_REQUIRED"},
	ErrAnalysisInProgress:  {http.StatusConflict, "RECRUIT_ANALYSIS_IN_PROGRESS"},
	ErrBatchTaskNotFound:   {http.StatusNotFound, "RECRUIT_BATCH_TASK_NOT_FOUND"},
	ErrResumeFileNotFound:  {http.StatusNotFound, "RECRUIT_RESUME_FILE_NOT_FOUND"},
	ErrSettingUnknown:      {http.StatusBadRequest, "RECRUIT_SETTING_UNKNOWN"},
	ErrAIModelsUnavailable: {http.StatusBadGateway, "RECRUIT_AI_MODELS_UNAVAILABLE"},
	ErrAINotConfigured:     {http.StatusServiceUnavailable, sseCodeAINotConfig},
}

func init() {
	for err, spec := range intakeSpecs {
		errorSpecs[err] = spec
	}
}

// failIntake answers the errors that carry details of their own, then everything else like fail.
func failIntake(c *gin.Context, err error) {
	var ft *FileTypeError
	var big *FileTooLargeError
	var many *BatchTooManyError
	var set *SettingInvalidError
	switch {
	case errors.As(err, &ft):
		response.Fail(c, http.StatusBadRequest, sseCodeFileUnsupport, ft.Error(), gin.H{"allowed": allowedExtensions(ft.Vision)})
	case errors.As(err, &big):
		response.Fail(c, http.StatusRequestEntityTooLarge, sseCodeFileTooLarge, big.Error(), gin.H{"max_mb": big.MaxMB})
	case errors.As(err, &many):
		response.Fail(c, http.StatusBadRequest, "RECRUIT_BATCH_TOO_MANY_FILES", many.Error(), gin.H{"max": many.Max})
	case errors.As(err, &set):
		details := gin.H{"key": set.Key}
		if set.Min != nil {
			details["min"] = *set.Min
		}
		if set.Max != nil {
			details["max"] = *set.Max
		}
		response.Fail(c, http.StatusBadRequest, "RECRUIT_SETTING_INVALID", set.Error(), details)
	default:
		fail(c, err)
	}
}
