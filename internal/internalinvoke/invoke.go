// Package internalinvoke 面板进程内 HTTP 自调用的安全旁路。
//
// AI 数据工具（api_request / MCP）需要在面板进程内调用自身 gin 路由，
// 但浏览器登录态无法复用到服务端构造的请求上。做法：
//   - 进程启动时生成一次性随机令牌（只存在于本进程内存，绝不落盘/外发）；
//   - 自调用请求携带令牌 + 目标用户 ID 两个请求头；
//   - EntranceGuard / AuthRequired 检测到令牌合法时直接以该用户身份放行；
//   - 外部请求即使伪造头也不知道令牌，且令牌随进程重启更换。
package internalinvoke

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

// 自调用专用请求头。
const (
	// #nosec G101 -- 这是请求头「名称」（非凭据值）；真正的令牌在 init 时随机生成，绝不写死
	TokenHeader = `X-GoPanel-Internal-Token`
	UserHeader  = `X-GoPanel-Internal-User`
	KeyHeader   = `X-GoPanel-Internal-APIKey`
)

// token 进程内随机令牌（init 生成；生成失败时为空 = 自调用永久禁用，安全兜底）。
var token = func() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ``
	}
	return hex.EncodeToString(buf)
}()

// Token 返回当前进程的自调用令牌；空串表示自调用不可用。
func Token() string { return token }

// Enabled 自调用旁路是否可用（令牌生成成功）。
func Enabled() bool { return strings.Compare(token, ``) != 0 }

// Mark 给进程内构造的请求打上自调用标记（令牌 + 用户身份）。
func Mark(r *http.Request, uid string) {
	MarkScoped(r, uid, ``)
}

// MarkScoped 在自调用请求上同时携带 API Key 标识；Key 为空时等同 Mark。
func MarkScoped(r *http.Request, uid, keyID string) {
	if r == nil || strings.Compare(token, ``) == 0 {
		return
	}
	r.Header.Set(TokenHeader, token)
	r.Header.Set(UserHeader, uid)
	if strings.Compare(keyID, ``) != 0 {
		r.Header.Set(KeyHeader, keyID)
	}
}

// APIKeyID 返回自调用请求携带的 API Key 标识；非自调用或未携带返回空串。
func APIKeyID(r *http.Request) string {
	if strings.Compare(UID(r), ``) == 0 {
		return ``
	}
	return strings.TrimSpace(r.Header.Get(KeyHeader))
}

// UID 校验请求是否为合法的进程内自调用；是则返回携带的用户 ID，否则返回空串。
// 合法要求：令牌头与本进程令牌完全一致，且用户头非空。
func UID(r *http.Request) string {
	if r == nil || strings.Compare(token, ``) == 0 {
		return ``
	}
	if strings.Compare(strings.TrimSpace(r.Header.Get(TokenHeader)), token) != 0 {
		return ``
	}
	return strings.TrimSpace(r.Header.Get(UserHeader))
}
