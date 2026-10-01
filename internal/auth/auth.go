// Package auth 提供登录、会话、RBAC、验证码与 OAuth2 能力。
//
// 替换对象：webcore 登录态、sessionstore、perm/role、captcha、oauth2s。
// 选型（近半年活跃库）：
//   - 会话：alexedwards/scs（gorilla/sessions 已归档，排除）
//   - RBAC：casbin
//   - 验证码：mojocn/base64Captcha
//   - 密码：bcrypt（cost=12），见 password.go
//   - OAuth2：golang.org/x/oauth2
//
// TODO(阶段1)：实现登录流程、会话中间件与 RBAC 接入。
package auth

// Authenticator 认证接口（阶段 1 实现）。
type Authenticator interface {
	// Login 校验账号密码并建立会话，返回会话标识。
	Login(username, password string) (sessionID string, err error)
	// Logout 注销指定会话。
	Logout(sessionID string) error
}
