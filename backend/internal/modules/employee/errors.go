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
	ErrCompanyRequired         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_COMPANY_REQUIRED", "请选择所属公司")
	ErrCompanyNotFound         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_COMPANY_NOT_FOUND", "所选公司不存在")
	ErrProjectNotFound         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_PROJECT_NOT_FOUND", "所选项目不存在")
	ErrDepartmentNotFound      = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DEPARTMENT_NOT_FOUND", "所选部门不存在") // details: {id}
	ErrDuplicateEmployeeNo     = apperrors.Def(http.StatusConflict, "EMPLOYEE_NO_TAKEN", "工号已存在")
	ErrDuplicateWeComUserID    = apperrors.Def(http.StatusConflict, "EMPLOYEE_WECOM_USERID_TAKEN", "该企业微信账号已被其他员工使用")
	ErrEmployeeAlreadyResigned = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_ALREADY_RESIGNED", "该员工已离职")
	ErrInvalidResignDate       = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_RESIGN_DATE_INVALID", "离职日期格式应为 YYYY-MM-DD")
	ErrInvalidEffectiveDate    = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_EFFECTIVE_DATE_INVALID", "生效日期格式应为 YYYY-MM-DD")
	ErrInvalidDate             = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_DATE_INVALID", "{{field}}格式应为 YYYY-MM-DD") // {field}: the JSON name
	ErrInvalidGender           = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_GENDER_INVALID", "性别只能是男或女")
	ErrInvalidBaseLevel        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_BASE_LEVEL_INVALID", "职级不正确")
	ErrInvalidSalaryFrequency  = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_SALARY_FREQUENCY_INVALID", "薪资周期只能是月薪、年薪或时薪")

	ErrWorkplaceNotFound        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_WORKPLACE_NOT_FOUND", "所选职场不存在")
	ErrWorkplaceInactive        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_WORKPLACE_INACTIVE", "所选职场已停用")
	ErrWorkplaceCompanyMismatch = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_WORKPLACE_COMPANY_MISMATCH", "职场不属于该员工所在公司")
	ErrBaseCityTooLong          = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_BASE_CITY_TOO_LONG", "Base地不能超过 50 个字符").With("max", maxBaseCityLen)
)

// The workplace errors of an import row name the workplace cell (and the company it was looked up in), since a row
// has no form to point at.
var (
	ErrImportWorkplaceNoCompany       = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_NO_COMPANY", "职场「{{workplace}}」无法设置：该员工没有所属公司")
	ErrImportCompanyHasNoWorkplaces   = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_COMPANY_NO_WORKPLACES", "该员工所属公司还没有职场，找不到「{{workplace}}」")
	ErrImportWorkplaceNotFound        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_NOT_FOUND", "公司「{{company}}」没有名为「{{workplace}}」的职场")
	ErrImportWorkplaceInactive        = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_INACTIVE", "职场「{{workplace}}」已停用，不能再分配给员工")
	ErrImportWorkplaceDeleted         = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_DELETED", "职场「{{workplace}}」不存在或已删除")
	ErrImportWorkplaceCompanyMismatch = apperrors.Def(http.StatusBadRequest, "EMPLOYEE_IMPORT_WORKPLACE_COMPANY_MISMATCH", "职场「{{workplace}}」不属于该员工所属的公司")
)
