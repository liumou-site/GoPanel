// Responses.go 登录失败锁定域的读操作响应体（出参）。
package loginlock

// UnlockResponse 解锁响应（本次实际解锁的 IP 列表）。
type UnlockResponse struct {
	Unlocked []string `json:"unlocked"` // 解锁列表
}

// Row 黑名单条目对外视图。
type Row struct {
	IP          string `json:"ip"`          // IP地址
	Failures    int    `json:"failures"`    // 失败次数
	LockedUntil int64  `json:"lockedUntil"` // 锁定截止
	Remaining   int    `json:"remaining"`   // 剩余秒数
}

// ConfigView 锁定策略视图。
type ConfigView struct {
	MaxFailures int `json:"maxFailures"` // 最大失败
	LockSeconds int `json:"lockSeconds"` // 锁定秒数
}

// StateResponse 黑名单列表与锁定策略响应（GET /login-lock）。
type StateResponse struct {
	List    []Row      `json:"list"`    // 列表
	Total   int        `json:"total"`   // 总计
	Enabled bool       `json:"enabled"` // 启用
	Config  ConfigView `json:"config"`  // 策略
}
