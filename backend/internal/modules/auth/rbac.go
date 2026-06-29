package auth

// Predefined roles
var (
	RoleAdmin        = &Role{ID: 1, Name: "系统管理员", Code: "admin", Description: "Full system administrator with all permissions"}
	RoleManager      = &Role{ID: 2, Name: "部门经理", Code: "manager", Description: "Department manager with project and allocation access"}
	RoleHR           = &Role{ID: 3, Name: "HR人员", Code: "hr", Description: "HR department member with employee and recruitment access"}
	RoleEmployee     = &Role{ID: 4, Name: "普通员工", Code: "employee", Description: "Regular employee with limited access"}
	RoleProjectMgr      = &Role{ID: 5, Name: "项目经理", Code: "project_manager", Description: "Project manager with project focus"}
	RoleAdministration  = &Role{ID: 6, Name: "行政", Code: "administration", Description: "Administration staff with asset management access"}
)

// Predefined permissions
var (
	// Employee permissions
	PermEmployeeRead   = &Permission{ID: 1, Name: "Read Employees", Code: "employee:read", Resource: "employee", Action: "read"}
	PermEmployeeWrite  = &Permission{ID: 2, Name: "Write Employees", Code: "employee:write", Resource: "employee", Action: "write"}
	PermEmployeeDelete = &Permission{ID: 3, Name: "Delete Employees", Code: "employee:delete", Resource: "employee", Action: "delete"}

	// Project permissions
	PermProjectRead    = &Permission{ID: 4, Name: "Read Projects", Code: "project:read", Resource: "project", Action: "read"}
	PermProjectWrite   = &Permission{ID: 5, Name: "Write Projects", Code: "project:write", Resource: "project", Action: "write"}
	PermProjectDelete  = &Permission{ID: 6, Name: "Delete Projects", Code: "project:delete", Resource: "project", Action: "delete"}

	// Allocation permissions
	PermAllocationRead  = &Permission{ID: 7, Name: "Read Allocation", Code: "allocation:read", Resource: "allocation", Action: "read"}
	PermAllocationWrite = &Permission{ID: 8, Name: "Write Allocation", Code: "allocation:write", Resource: "allocation", Action: "write"}

	// HR permissions
	PermHRRead   = &Permission{ID: 9, Name: "Read HR", Code: "hr:read", Resource: "hr", Action: "read"}
	PermHRWrite  = &Permission{ID: 10, Name: "Write HR", Code: "hr:write", Resource: "hr", Action: "write"}

	// Admin permissions
	PermAdminAll = &Permission{ID: 100, Name: "Full Admin", Code: "admin:all", Resource: "*", Action: "*"}

	// Asset permissions
	PermAssetRead  = &Permission{ID: 11, Name: "Read Assets", Code: "asset:read", Resource: "asset", Action: "read"}
	PermAssetWrite = &Permission{ID: 12, Name: "Write Assets", Code: "asset:write", Resource: "asset", Action: "write"}
)

// RBACManager manages role-based access control
type RBACManager struct {
	roles       map[int]*Role
	permissions map[int]*Permission
	rolePerms   map[int][]int // role_id -> permission_ids
}

// NewRBACManager creates a new RBAC manager
func NewRBACManager() *RBACManager {
	rbac := &RBACManager{
		roles:       make(map[int]*Role),
		permissions: make(map[int]*Permission),
		rolePerms:   make(map[int][]int),
	}

	// Initialize default roles
	rbac.roles[RoleAdmin.ID] = RoleAdmin
	rbac.roles[RoleManager.ID] = RoleManager
	rbac.roles[RoleHR.ID] = RoleHR
	rbac.roles[RoleEmployee.ID] = RoleEmployee
	rbac.roles[RoleProjectMgr.ID] = RoleProjectMgr
	rbac.roles[RoleAdministration.ID] = RoleAdministration

	// Initialize default permissions
	rbac.permissions[PermEmployeeRead.ID] = PermEmployeeRead
	rbac.permissions[PermEmployeeWrite.ID] = PermEmployeeWrite
	rbac.permissions[PermEmployeeDelete.ID] = PermEmployeeDelete
	rbac.permissions[PermProjectRead.ID] = PermProjectRead
	rbac.permissions[PermProjectWrite.ID] = PermProjectWrite
	rbac.permissions[PermProjectDelete.ID] = PermProjectDelete
	rbac.permissions[PermAllocationRead.ID] = PermAllocationRead
	rbac.permissions[PermAllocationWrite.ID] = PermAllocationWrite
	rbac.permissions[PermHRRead.ID] = PermHRRead
	rbac.permissions[PermHRWrite.ID] = PermHRWrite
	rbac.permissions[PermAdminAll.ID] = PermAdminAll
	rbac.permissions[PermAssetRead.ID] = PermAssetRead
	rbac.permissions[PermAssetWrite.ID] = PermAssetWrite

	// Assign permissions to roles
	rbac.rolePerms[RoleAdmin.ID] = []int{PermAdminAll.ID}
	rbac.rolePerms[RoleManager.ID] = []int{
		PermEmployeeRead.ID, PermProjectRead.ID, PermProjectWrite.ID,
		PermAllocationRead.ID, PermAllocationWrite.ID,
	}
	rbac.rolePerms[RoleHR.ID] = []int{
		PermEmployeeRead.ID, PermEmployeeWrite.ID,
		PermHRRead.ID, PermHRWrite.ID,
	}
	rbac.rolePerms[RoleEmployee.ID] = []int{
		PermEmployeeRead.ID, PermProjectRead.ID, PermAllocationRead.ID,
	}
	rbac.rolePerms[RoleProjectMgr.ID] = []int{
		PermProjectRead.ID, PermProjectWrite.ID,
		PermAllocationRead.ID, PermAllocationWrite.ID,
	}
	rbac.rolePerms[RoleAdministration.ID] = []int{
		PermAssetRead.ID, PermAssetWrite.ID,
	}

	return rbac
}

// GetRole gets a role by ID
func (r *RBACManager) GetRole(roleID int) *Role {
	return r.roles[roleID]
}

// GetRoleByCode gets a role by code
func (r *RBACManager) GetRoleByCode(code string) *Role {
	for _, role := range r.roles {
		if role.Code == code {
			return role
		}
	}
	return nil
}

// GetRolePermissions gets permissions for a role
func (r *RBACManager) GetRolePermissions(roleID int) []*Permission {
	permIDs := r.rolePerms[roleID]
	perms := make([]*Permission, 0, len(permIDs))
	for _, pid := range permIDs {
		if perm := r.permissions[pid]; perm != nil {
			perms = append(perms, perm)
		}
	}
	return perms
}

// HasPermission checks if a role has a specific permission
func (r *RBACManager) HasPermission(roleID int, permCode string) bool {
	// Admin has all permissions
	if roleID == RoleAdmin.ID {
		return true
	}

	permIDs := r.rolePerms[roleID]
	for _, pid := range permIDs {
		if perm := r.permissions[pid]; perm != nil {
			if perm.Code == permCode {
				return true
			}
		}
	}
	return false
}

// HasResourceAction checks if a role has permission on resource with action
func (r *RBACManager) HasResourceAction(roleID int, resource, action string) bool {
	// Admin has all permissions
	if roleID == RoleAdmin.ID {
		return true
	}

	permIDs := r.rolePerms[roleID]
	for _, pid := range permIDs {
		if perm := r.permissions[pid]; perm != nil {
			if perm.Resource == resource && perm.Action == action {
				return true
			}
			if perm.Resource == "*" && perm.Action == "*" {
				return true
			}
		}
	}
	return false
}

// CheckUserPermission checks if user with roles has permission
func (r *RBACManager) CheckUserPermission(roleIDs []int, permCode string) bool {
	for _, roleID := range roleIDs {
		if r.HasPermission(roleID, permCode) {
			return true
		}
	}
	return false
}
