package errors

import "net/http"

// "Does not exist" of the records several modules point at, answered with 404 when the id is in the path. They
// live here so that every module uses the same code without importing the others.
var (
	EmployeeNotFound   = Def(http.StatusNotFound, "EMPLOYEE_NOT_FOUND", "员工不存在")
	ProjectNotFound    = Def(http.StatusNotFound, "PROJECT_NOT_FOUND", "项目不存在")
	ClientNotFound     = Def(http.StatusNotFound, "CLIENT_NOT_FOUND", "客户不存在")
	CompanyNotFound    = Def(http.StatusNotFound, "COMPANY_NOT_FOUND", "公司不存在")
	DepartmentNotFound = Def(http.StatusNotFound, "DEPARTMENT_NOT_FOUND", "部门不存在")
	WorkplaceNotFound  = Def(http.StatusNotFound, "WORKPLACE_NOT_FOUND", "职场不存在")
	AssignmentNotFound = Def(http.StatusNotFound, "ASSIGNMENT_NOT_FOUND", "分配记录不存在")
)
