// Responses.go 当前登录用户域的读操作响应体（出参）。
package user

// InfoResponse 当前登录用户信息响应（GET /user/info）。
type InfoResponse struct {
	ID       uint     `json:"id"`       // ID
	Username string   `json:"username"` // 用户名
	Name     string   `json:"name"`     // 名称
	Mobile   string   `json:"mobile"`   // 手机号
	Roles    []string `json:"roles"`    // 角色列表
}

// PasswordChangeResponse 修改密码响应（POST /user/password）。
type PasswordChangeResponse struct {
	Username string `json:"username"` // 用户名
}
