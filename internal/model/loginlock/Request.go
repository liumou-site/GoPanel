// Request.go 登录失败锁定域的写操作请求体（入参）。
package loginlock

// UnlockRequest 解锁请求体（POST /login-lock/unlock）。
type UnlockRequest struct {
	IP string `json:"ip"` // IP地址
}
