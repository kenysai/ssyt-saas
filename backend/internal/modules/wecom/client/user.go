package client

import (
	"context"
	"fmt"
	"net/url"
)

// UserResponse represents WeCom user info
// See: https://developer.work.weixin.qq.com/document/path/90193
type UserResponse struct {
	APIResponse
	UserID         string `json:"UserId"`          // 企业内唯一用户ID
	Name           string `json:"name"`            // 成员名称
	EnglishName    string `json:"english_name"`    // 英文名
	Alias          string `json:"alias"`           // 成员别名
	Department     []int  `json:"department"`      // 成员所属部门id列表
	MainDepartment int    `json:"main_department"` // 主部门ID
	Position       string `json:"position"`        // 职务信息
	ExternalPosition string `json:"external_position"` // 对外职务
	Mobile         string `json:"mobile"`          // 手机号码
	HideMobile     int    `json:"hide_mobile"`     // 是否隐藏手机号: 1=隐藏, 0=不隐藏
	Telephone      string `json:"telephone"`       // 座机
	Email          string `json:"email"`           // 邮箱
	Avatar         string `json:"avatar"`          // 头像url
	ThumbAvatar    string `json:"thumb_avatar"`    // 头像缩略图url
	QRCode         string `json:"qr_code"`         // 员工个人二维码
	Status         int    `json:"status"`          // 激活状态: 1=已激活, 2=已禁用, 4=未激活, 5=退出企业
	// IsLeaderInDept is aligned with Department: 1 where the member leads that department.
	IsLeaderInDept []int `json:"is_leader_in_dept"`
	Gender         string `json:"gender"`          // 性别: 1=男, 2=女
}

// GetUser gets user info by user ID
func (c *Client) GetUser(ctx context.Context, userID string) (*UserResponse, error) {
	var result UserResponse
	err := c.Get(ctx, "/user/get?userid="+userID, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UserInfoByCodeResponse represents user info from auth code
type UserInfoByCodeResponse struct {
	APIResponse
	UserID string `json:"UserId"`
	DeviceID string `json:"DeviceId"`
	OpenID string `json:"OpenId"`  // Non-enterprise WeChat open ID
	UserInfo struct {
		UserID string `json:"userid"` // Enterprise user ID
		Name   string `json:"name"`
		Avatar string `json:"avatar"`
	} `json:"user_info"`
}

// GetUserByCode gets the login identity from the code returned by the QR-code
// login redirect. WeCom reads the code from the query string of a GET request:
// https://developer.work.weixin.qq.com/document/path/98177
// The response uses lowercase "userid"; encoding/json matches it to UserId
// case-insensitively.
func (c *Client) GetUserByCode(ctx context.Context, code string) (*UserInfoByCodeResponse, error) {
	var result UserInfoByCodeResponse
	err := c.Get(ctx, "/auth/getuserinfo?code="+url.QueryEscape(code), &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UserInfoByOAuthCodeResponse represents user info from OAuth code
type UserInfoByOAuthCodeResponse struct {
	APIResponse
	UserID string `json:"UserId"` // Enterprise user ID, only if user in enterprise
	DeviceID string `json:"DeviceId"`
	OpenID string `json:"OpenId"`
}

// GetUserByOAuthCode gets user info from OAuth code (Web OAuth)
func (c *Client) GetUserByOAuthCode(ctx context.Context, code string) (*UserInfoByOAuthCodeResponse, error) {
	var result UserInfoByOAuthCodeResponse
	err := c.Get(ctx, "/user/getuserinfo?code="+url.QueryEscape(code), &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateUserRequest is the body of /user/create. English name is not part of it: WeCom has no writable field for it.
type CreateUserRequest struct {
	UserID         string `json:"userid"`
	Name           string `json:"name"`
	Alias          string `json:"alias,omitempty"`
	Mobile         string `json:"mobile,omitempty"`
	Department     []int  `json:"department"`
	Position       string `json:"position,omitempty"`
	Gender         int    `json:"gender,omitempty"`
	Email          string `json:"email,omitempty"`
	Telephone      string `json:"telephone,omitempty"`
	Address        string `json:"address,omitempty"`
	MainDepartment int    `json:"main_department,omitempty"`
}

// CreateUser creates a member. WeCom answers 60004 when the userid already exists.
func (c *Client) CreateUser(ctx context.Context, req *CreateUserRequest) error {
	var result APIResponse
	return c.Post(ctx, "/user/create", req, &result)
}

// UpdateUserRequest is the body of /user/update. An empty field is left unchanged, which is what a push from this
// system wants: a value this system does not know is not a value to clear.
type UpdateUserRequest struct {
	UserID         string `json:"userid"`
	Name           string `json:"name,omitempty"`
	Alias          string `json:"alias,omitempty"`
	Mobile         string `json:"mobile,omitempty"`
	Department     []int  `json:"department,omitempty"`
	Position       string `json:"position,omitempty"`
	Gender         int    `json:"gender,omitempty"`
	Email          string `json:"email,omitempty"`
	Telephone      string `json:"telephone,omitempty"`
	Address        string `json:"address,omitempty"`
	MainDepartment int    `json:"main_department,omitempty"`
	IsLeaderInDept []int  `json:"is_leader_in_dept,omitempty"`
}

// UpdateUser updates a member. It answers 60111 when the member does not exist, which is how wecomcheck proves write
// permission without changing anyone.
func (c *Client) UpdateUser(ctx context.Context, req *UpdateUserRequest) error {
	var result APIResponse
	return c.Post(ctx, "/user/update", req, &result)
}

// UserListResponse represents list of users
type UserListResponse struct {
	APIResponse
	UserList []UserResponse `json:"userlist"`
}

// GetDepartmentUsers gets users in a department
func (c *Client) GetDepartmentUsers(ctx context.Context, departmentID int) (*UserListResponse, error) {
	var result UserListResponse
	err := c.Get(ctx, fmt.Sprintf("/user/list?department_id=%d", departmentID), &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}