// Request.go 当前登录用户域的写操作请求体（入参）。
package user

// PasswordChangeRequest 修改密码请求（POST /user/password）。
//
// 两个字段均为 SM2 加密后的密码密文（hex），与登录加密契约一致（防明文上送）。
type PasswordChangeRequest struct {
	OldPass string `json:"old_pass"` // 原密码（SM2 密文）
	NewPass string `json:"new_pass"` // 新密码（SM2 密文）
}
