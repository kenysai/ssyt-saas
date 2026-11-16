package employee

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

const maxBaseCityLen = 50

// The errors of the employee module. A company, project, department or workplace the request refers to that does not
// exist is a 400 of this module (the id is in the body); an employee the path names that does not exist is the
// shared 404 EMPLOYEE_NOT_FOUND.
var (
	ErrEmployeeNotFound        = apperrors.EmployeeNotFound
	ErrEmployeeNameRequired    = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_NAME_REQUIRED", "员工姓名不能为空")
	ErrImportEmployeeNotFound  = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_EMPLOYEE_NOT_FOUND", "找不到姓名对应的员工")
	ErrImportNameAmbiguous     = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_NAME_AMBIGUOUS", "有多名员工叫「{{name}}」，无法按姓名匹配")
	ErrCompanyRequired         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_COMPANY_REQUIRED", "请选择所属公司")
	ErrCompanyNotFound         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_COMPANY_NOT_FOUND", "所选公司不存在")
	ErrProjectNotFound         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_PROJECT_NOT_FOUND", "所选项目不存在")
	ErrDepartmentNotFound      = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DEPARTMENT_NOT_FOUND", "所选部门不存在") // details: {id}
	ErrDuplicateEmployeeNo     = apperrors.Def(http.StatusConflict, "EMPLOYEE_NO_TAKEN", "工号已存在")
	ErrDuplicateWeComUserID    = apperrors.Def(http.StatusConflict, "EMPLOYEE_WECOM_USERID_TAKEN", "该企业微信账号已被其他员工使用")
	ErrEmployeeAlreadyResigned = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_ALREADY_RESIGNED", "该员工已离职")
	ErrInvalidResignDate       = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_RESIGN_DATE_INVALID", "离职日期格式应为 YYYY-MM-DD")
	ErrResignFutureAssignment  = apperrors.Def(http.StatusConflict, "EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT", "该员工有 {{count}} 项投入在离职日期之后才开始，请先在项目中移除") // details: {count}
	ErrInvalidEffectiveDate    = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_EFFECTIVE_DATE_INVALID", "生效日期格式应为 YYYY-MM-DD")
	ErrInvalidDate             = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DATE_INVALID", "{{field}}格式应为 YYYY-MM-DD") // {field}: the JSON name
	ErrInvalidGender           = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_GENDER_INVALID", "性别只能是男或女")
	ErrInvalidBaseLevel        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_BASE_LEVEL_INVALID", "职级不正确")
	ErrInvalidSalaryFrequency  = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_SALARY_FREQUENCY_INVALID", "薪资周期只能是月薪、年薪或时薪")
	ErrSalaryDateTaken         = apperrors.Def(http.StatusConflict, "EMPLOYEE_SALARY_DATE_TAKEN", "该生效日期已有一条薪资记录")
	ErrSalaryRecordNotFound    = apperrors.Def(http.StatusNotFound, "EMPLOYEE_SALARY_RECORD_NOT_FOUND", "薪资记录不存在")
	ErrDisciplineKindInvalid     = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISCIPLINE_KIND_INVALID", "类型只能是奖励或处罚")
	ErrDisciplineCategoryInvalid = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISCIPLINE_CATEGORY_INVALID", "分类与所选类型不匹配")
	ErrDisciplineDateFuture      = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISCIPLINE_DATE_INVALID", "发生日期格式应为 YYYY-MM-DD，且不能晚于今天")
	ErrDisciplineNotFound        = apperrors.Def(http.StatusNotFound, "EMPLOYEE_DISCIPLINE_NOT_FOUND", "奖惩记录不存在")
	ErrAttachmentNotFound        = apperrors.Def(http.StatusNotFound, "EMPLOYEE_DISCIPLINE_ATTACHMENT_NOT_FOUND", "附件不存在")
	ErrAttachmentRequired        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISCIPLINE_ATTACHMENT_REQUIRED", "请选择要上传的文件")
	ErrAttachmentTooLarge        = apperrors.Def(http.StatusRequestEntityTooLarge, "EMPLOYEE_DISCIPLINE_ATTACHMENT_TOO_LARGE", "附件不能超过 10 MB")
	ErrAttachmentType            = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISCIPLINE_ATTACHMENT_TYPE", "附件只能是 PDF、PNG、JPG 或 DOCX")
	ErrAttachmentLimit           = apperrors.Def(http.StatusConflict, "EMPLOYEE_DISCIPLINE_ATTACHMENT_LIMIT", "每条记录最多 5 个附件")

	ErrWorkplaceNotFound = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_WORKPLACE_NOT_FOUND", "所选职场不存在")
	ErrWorkplaceInactive = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_WORKPLACE_INACTIVE", "所选职场已停用")
	ErrBaseCityTooLong   = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_BASE_CITY_TOO_LONG", "Base地不能超过 50 个字符").With("max", maxBaseCityLen)

	// The Base地 may be a dictionary city (district_code) or a hand-typed text (base_city), never both; a code that
	// names no live row of the dictionary (000236) is refused rather than stored for a display that would be empty.
	ErrEmployeeCityConflict    = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_CITY_CONFLICT", "Base 地与手填城市只能填一个")
	ErrEmployeeDistrictUnknown = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DISTRICT_UNKNOWN", "所选城市不存在")
)

// The workplace errors of an import row name the workplace cell (and the company it was looked up in), since a row
// has no form to point at.
var (
	ErrImportWorkplaceNotFound = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_NOT_FOUND", "找不到名为「{{workplace}}」的职场")
	ErrImportWorkplaceInactive = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_INACTIVE", "职场「{{workplace}}」已停用，不能再分配给员工")
	ErrImportWorkplaceDeleted  = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_DELETED", "职场「{{workplace}}」不存在或已删除")
)
