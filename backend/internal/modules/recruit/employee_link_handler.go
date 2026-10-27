package recruit

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// WithEmployees gives the handler the employee module; without it the candidate-to-employee routes are not
// registered.
func (h *Handler) WithEmployees(e EmployeeCreator) *Handler {
	h.service.SetEmployees(e)
	return h
}

const ctxEmployeeSalary = "recruit.employee_salary"

// registerEmployeeLinkRoutes registers the routes that turn a candidate into an employee (called at the end of
// RegisterRoutes). They carry the recruitment owner scope (which candidates) and the employee data scope (which
// employees the answers may name). Writing needs both sides' permissions: a person who may only edit candidates
// cannot create employees through here, nor the other way round.
func (h *Handler) registerEmployeeLinkRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	if h.service.employees == nil {
		return
	}
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	createEmployee := rbac.RequireDBPermission("employee:create")
	viewEmployee := rbac.RequireDBPermission("employee:view")
	// the pay of the draft is the pay of the employee record: employee:view-salary, not the personal fields
	salary := func(c *gin.Context) {
		c.Set(ctxEmployeeSalary, rbac.HasDBPermission(c, "employee:view-salary"))
	}

	cands := r.Group("/candidates", rbac.InjectRecruitScope(), rbac.InjectDataScope(), salary)
	cands.GET("/:id/employee-link", view, h.GetEmployeeLink)
	cands.GET("/:id/employee-draft", edit, createEmployee, h.GetEmployeeDraft)
	cands.POST("/:id/create-employee", edit, createEmployee, h.CreateEmployee)
	cands.POST("/:id/link-employee", edit, viewEmployee, h.LinkEmployee)
	cands.DELETE("/:id/employee-link", edit, h.UnlinkEmployee)
}

// employeeScope is the requester's employee data scope.
func employeeScope(c *gin.Context) EmployeeScope {
	return EmployeeScope{Limited: auth.GetDataScope(c) == "department", DeptIDs: auth.GetScopeDeptIDs(c)}
}

func canWriteSalary(c *gin.Context) bool {
	v, _ := c.Get(ctxEmployeeSalary)
	ok, _ := v.(bool)
	return ok
}

// GetEmployeeLink handles GET /api/candidates/:id/employee-link.
func (h *Handler) GetEmployeeLink(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	info, err := h.service.EmployeeLink(c.Request.Context(), id, employeeScope(c))
	if err != nil {
		failLink(c, err)
		return
	}
	response.OK(c, info)
}

// GetEmployeeDraft handles GET /api/candidates/:id/employee-draft.
func (h *Handler) GetEmployeeDraft(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	draft, err := h.service.EmployeeDraft(c.Request.Context(), id, employeeScope(c), canWriteSalary(c))
	if err != nil {
		failLink(c, err)
		return
	}
	response.OK(c, draft)
}

// CreateEmployee handles POST /api/candidates/:id/create-employee.
func (h *Handler) CreateEmployee(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in CreateEmployeeInput
	if !bind(c, &in) {
		return
	}
	res, err := h.service.CreateEmployee(c.Request.Context(), actor(c), id, &in, employeeScope(c), canWriteSalary(c))
	if err != nil {
		failLink(c, err)
		return
	}
	// ids and switches only: no name, phone, email or pay
	audit.SetSummary(c, "从候选人创建员工档案")
	audit.Detail(c, "candidate_id", id)
	audit.Detail(c, "employee_id", res.Employee.ID)
	audit.Detail(c, "duplicate_confirmed", in.ConfirmDuplicates)
	audit.Detail(c, "mark_onboarded", in.MarkOnboarded)
	audit.Detail(c, "write_salary", in.WriteSalary)
	response.Created(c, res)
}

// LinkEmployee handles POST /api/candidates/:id/link-employee.
func (h *Handler) LinkEmployee(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in LinkEmployeeInput
	if !bind(c, &in) {
		return
	}
	res, err := h.service.LinkEmployee(c.Request.Context(), actor(c), id, &in, employeeScope(c))
	if err != nil {
		failLink(c, err)
		return
	}
	audit.SetSummary(c, "把候选人关联到现有员工")
	audit.Detail(c, "candidate_id", id)
	audit.Detail(c, "employee_id", res.Employee.ID)
	audit.Detail(c, "mark_onboarded", in.MarkOnboarded)
	response.OK(c, res)
}

// UnlinkEmployee handles DELETE /api/candidates/:id/employee-link.
func (h *Handler) UnlinkEmployee(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	employeeID, err := h.service.UnlinkEmployee(c.Request.Context(), actor(c), id)
	if err != nil {
		failLink(c, err)
		return
	}
	audit.SetSummary(c, "取消候选人与员工档案的关联")
	audit.Detail(c, "candidate_id", id)
	if employeeID > 0 {
		audit.Detail(c, "employee_id", employeeID)
	}
	response.OK(c, gin.H{"linked": false})
}
