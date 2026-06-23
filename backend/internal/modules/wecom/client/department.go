package client

import (
	"context"
	"fmt"
)

// Department represents a WeCom department
// See: https://developer.work.weixin.qq.com/document/path/90195
type Department struct {
	ID               int      `json:"id"`                // 部门ID
	Name             string   `json:"name"`              // 部门名称
	ParentID         int      `json:"parentid"`          // 父部门ID
	Order            int      `json:"order"`             // 在父部门中的次序值
	DepartmentLeader []string `json:"department_leader"` // 部门负责人的UserID列表
	HideDept         int      `json:"hide_dept"`         // 是否隐藏该部门: 1=隐藏, 0=不隐藏
}

// DepartmentListResponse represents list of departments
type DepartmentListResponse struct {
	APIResponse
	Department []Department `json:"department"`
}

// GetDepartmentList gets all departments
func (c *Client) GetDepartmentList(ctx context.Context) (*DepartmentListResponse, error) {
	var result DepartmentListResponse
	err := c.Get(ctx, "/department/list", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DepartmentResponse represents a single department response
type DepartmentResponse struct {
	APIResponse
	Department Department `json:"department"`
}

// GetDepartment gets a single department by ID
func (c *Client) GetDepartment(ctx context.Context, id int) (*DepartmentResponse, error) {
	var result DepartmentResponse
	err := c.Get(ctx, fmt.Sprintf("/department/get?id=%d", id), &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateDepartmentRequest is the request to create a department
type CreateDepartmentRequest struct {
	Name             string   `json:"name"`
	ParentID         int      `json:"parentid"`
	Order            int      `json:"order,omitempty"`
	ID               int      `json:"id,omitempty"`               // Optional, will auto-generate if not provided
	DepartmentLeader []string `json:"department_leader,omitempty"` // 部门负责人的UserID列表
	HideDept         int      `json:"hide_dept,omitempty"`        // 是否隐藏该部门
}

// CreateDepartmentResponse represents create department response
type CreateDepartmentResponse struct {
	APIResponse
	ID int `json:"id"`
}

// CreateDepartment creates a new department
func (c *Client) CreateDepartment(ctx context.Context, req *CreateDepartmentRequest) (*CreateDepartmentResponse, error) {
	var result CreateDepartmentResponse
	err := c.Post(ctx, "/department/create", req, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateDepartmentRequest is the request to update a department
type UpdateDepartmentRequest struct {
	ID               int      `json:"id"`
	Name             string   `json:"name,omitempty"`
	ParentID         int      `json:"parentid,omitempty"`
	Order            int      `json:"order,omitempty"`
	DepartmentLeader []string `json:"department_leader,omitempty"` // 部门负责人的UserID列表
	HideDept         int      `json:"hide_dept,omitempty"`        // 是否隐藏该部门
}

// UpdateDepartment updates a department
func (c *Client) UpdateDepartment(ctx context.Context, req *UpdateDepartmentRequest) error {
	var result APIResponse
	return c.Post(ctx, "/department/update", req, &result)
}

// DeleteDepartment deletes a department by ID
func (c *Client) DeleteDepartment(ctx context.Context, id int) error {
	var result APIResponse
	return c.Get(ctx, fmt.Sprintf("/department/delete?id=%d", id), &result)
}