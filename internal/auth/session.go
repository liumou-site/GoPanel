// 会话管理（alexedwards/scs）。
package auth

import (
	"encoding/gob"
	"net/http"
	"time"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"

	"github.com/alexedwards/scs/v2"
)

func init() {
	// scs 默认以 gob 编码会话数据，自定义类型必须显式注册
	gob.Register(&ngingdata.User{})
}

// 会话键名（导出供 middleware/handler 使用）
const (
	SessionUserID      = "user_id"
	SessionUser        = "user"
	SessionAuthVersion = "auth_version"
)

// SessionManager 封装 scs 会话管理器。
type SessionManager struct {
	// SessionManager scs 原生会话管理器（提供 Get/Put/Destroy 等方法）
	*scs.SessionManager
}

// NewSessionManager 创建会话管理器。
// 默认：24 小时过期、HttpOnly Cookie；存储默认内存，
// 生产环境可换 SQL/Redis 存储（scs 官方 store 包）。
// secure 为 true 时 Cookie 仅经 HTTPS 传输（HTTPS 部署必须开启，
// 否则会话 Cookie 会随明文 HTTP 泄露）；由 cfg.Server.CookieSecure 驱动。
func NewSessionManager(secure bool) *SessionManager {
	m := scs.New()
	m.Lifetime = 24 * time.Hour
	m.IdleTimeout = 2 * time.Hour
	m.Cookie.Name = "gopanel_session"
	m.Cookie.HttpOnly = true
	m.Cookie.SameSite = http.SameSiteLaxMode
	m.Cookie.Secure = secure
	return &SessionManager{m}
}

// SetUser 写入登录用户（userId + 认证版本 + 用户对象）。
func (m *SessionManager) SetUser(r *http.Request, userID string, authVersion uint, user any) {
	m.Put(r.Context(), SessionUserID, userID)
	m.Put(r.Context(), SessionAuthVersion, authVersion)
	m.Put(r.Context(), SessionUser, user)
}

// GetAuthVersion 读取当前会话绑定用户的认证版本。
func (m *SessionManager) GetAuthVersion(r *http.Request) uint {
	v := m.GetInt64(r.Context(), SessionAuthVersion)
	if v <= 0 {
		return 0
	}
	// #nosec G115 -- 认证版本由 gopanel_user.auth_version 递增写入，非负且不会超过 uint 范围
	return uint(v)
}

// GetUserID 读取当前登录用户 ID，未登录返回空串。
func (m *SessionManager) GetUserID(r *http.Request) string {
	return m.GetString(r.Context(), SessionUserID)
}

// DestroyUser 清除登录态（登出）。
func (m *SessionManager) DestroyUser(r *http.Request) {
	_ = m.Destroy(r.Context())
}
