// entrance.go 安全入口的请求传递约定（对齐 1Panel 线格式）。
//
// 1Panel 中登录请求以请求头 `EntranceCode`（base64）或 Cookie
// `SecurityEntrance`（base64）携带安全入口路径；本文件仅定义两处常量，
// 读写逻辑在 handler 层（internal/handler/auth）。
package auth

const (
	// EntranceHeaderName 安全入口请求头（base64 编码，1Panel 同款）
	EntranceHeaderName = `EntranceCode`
	// EntranceCookieName 登录成功后回写的安全入口 Cookie（base64 编码）
	EntranceCookieName = `SecurityEntrance`
)
