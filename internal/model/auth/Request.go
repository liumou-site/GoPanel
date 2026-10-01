// Request.go 登录/入口域的写操作请求体（入参）。
package auth

// LoginRequest 登录请求体（对齐新前端：user/pass + captchaId/code）。
type LoginRequest struct {
	User      string `json:"user" binding:"required"` // 登录用户名
	Pass      string `json:"pass" binding:"required"` // SM2 加密后的密码密文（hex）
	CaptchaID string `json:"captchaId"`               // 图形验证码ID
	Code      string `json:"code"`                    // 图形验证码
}
