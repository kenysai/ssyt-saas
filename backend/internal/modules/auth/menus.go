package auth

// Menu codes. A menu code decides only which entry a role SEES in the sidebar and which page it can
// open. What the role may read or do inside that page is decided by its permissions (role_permissions)
// and data scope; the two are set separately in the role editor and never stand in for each other.
//
// This list is the one place menu codes are defined. The role editor offers exactly these, so a code
// the frontend uses can always be granted, and a code nothing uses cannot be.
const (
	MenuDashboard      = "menu:dashboard"
	MenuDepartments    = "menu:departments"
	MenuEmployees      = "menu:employees"
	MenuProjects       = "menu:projects"
	MenuAllocation     = "menu:allocation"
	MenuHR             = "menu:hr"
	MenuAssets         = "menu:assets"
	MenuReports        = "menu:reports"
	MenuTools          = "menu:tools"
	MenuSystemSettings = "menu:system-settings"
)

// MenuDef is one entry of the sidebar as the role editor lists it.
type MenuDef struct {
	Code string `json:"code"`
	// Name is shown in the editor; the frontend may translate it by code.
	Name string `json:"name"`
	// Needs lists the permissions a role needs for the page behind the menu to load; the editor warns when
	// a role shows the menu without them. Any one of an inner list satisfies it.
	Needs [][]string `json:"needs"`
}

// Menus is the sidebar, in order.
var Menus = []MenuDef{
	{MenuDashboard, "仪表盘", [][]string{{"dashboard:view", "report:view"}}},
	{MenuDepartments, "部门管理", [][]string{{"department:view"}}},
	{MenuEmployees, "员工管理", [][]string{{"employee:view"}}},
	{MenuProjects, "项目管理", [][]string{{"project:view"}}},
	{MenuAllocation, "人员分配", [][]string{{"allocation:view"}}},
	{MenuHR, "招聘管理", [][]string{{"recruit:view"}}},
	{MenuAssets, "资产管理", [][]string{{"asset:view"}}},
	{MenuReports, "数据报表", [][]string{{"report:view"}}},
	{MenuTools, "工具箱", [][]string{{"invoice:view"}}},
	{MenuSystemSettings, "系统设置", nil},
}

// IsMenuCode reports whether code is one of Menus.
func IsMenuCode(code string) bool {
	for _, m := range Menus {
		if m.Code == code {
			return true
		}
	}
	return false
}

// allMenuCodes is what an administrator sees.
func allMenuCodes() []string {
	out := make([]string, 0, len(Menus))
	for _, m := range Menus {
		out = append(out, m.Code)
	}
	return out
}
