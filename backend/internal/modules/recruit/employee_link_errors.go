package recruit

import (
	"errors"
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Business errors of turning a candidate into an employee. They are merged into errorSpecs in init() (the way
// offer_errors.go does), so errorSpecs itself is not edited.
var (
	ErrEmployeeStatusNotEligible = errors.New("只有「待入职」或「已入职」且在招聘流程中的候选人可以创建员工档案")
	ErrEmployeeNoAcceptedOffer   = errors.New("该候选人没有已接受的 Offer，无法按 Offer 创建员工档案")
	ErrEmployeeAlreadyLinked     = errors.New("该候选人已创建员工档案")
	ErrEmployeeDuplicate         = errors.New("系统里已有可能是同一个人的员工（手机号或邮箱相同），请改为关联到该员工")
	ErrEmployeeDuplicateConfirm  = errors.New("系统里已有可能是同一个人的员工，请确认不是同一个人后再创建")
	ErrEmployeeTaken             = errors.New("该员工已关联另一位候选人")
	ErrEmployeeSalaryForbidden   = errors.New("没有权限写入薪资")
)

var employeeLinkErrorSpecs = map[error]errorSpec{
	ErrEmployeeStatusNotEligible: {http.StatusConflict, "RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE"},
	ErrEmployeeNoAcceptedOffer:   {http.StatusConflict, "RECRUIT_EMPLOYEE_NO_ACCEPTED_OFFER"},
	ErrEmployeeAlreadyLinked:     {http.StatusConflict, "RECRUIT_EMPLOYEE_ALREADY_LINKED"},
	ErrEmployeeDuplicate:         {http.StatusConflict, "RECRUIT_EMPLOYEE_DUPLICATE"},
	ErrEmployeeDuplicateConfirm:  {http.StatusConflict, "RECRUIT_EMPLOYEE_DUPLICATE_CONFIRM"},
	ErrEmployeeTaken:             {http.StatusConflict, "RECRUIT_EMPLOYEE_TAKEN"},
	ErrEmployeeSalaryForbidden:   {http.StatusForbidden, "RECRUIT_EMPLOYEE_SALARY_FORBIDDEN"},
}

func init() {
	for err, spec := range employeeLinkErrorSpecs {
		if _, dup := errorSpecs[err]; dup {
			panic("recruit: error registered twice: " + err.Error())
		}
		errorSpecs[err] = spec
	}
}

// failLink is the answer of the employee-link endpoints. An AppError (the employee module's own errors, which
// the employee creation passes through: EMPLOYEE_NAME_REQUIRED, EMPLOYEE_WORKPLACE_*, ...) goes through
// response.Error; fail() would turn it into a 500. Everything else is a RECRUIT_* error (failOffer keeps the
// details of the duplicate answers).
func failLink(c *gin.Context, err error) {
	var ae *apperrors.AppError
	if errors.As(err, &ae) {
		response.Error(c, err)
		return
	}
	failOffer(c, err)
}

// linkErrorCode is the RECRUIT_* code of a sentinel of this file (for the "reason" of the link status).
func linkErrorCode(err error) string { return employeeLinkErrorSpecs[err].code }
