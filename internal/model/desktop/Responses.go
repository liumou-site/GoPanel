// Responses.go 宿主机远程桌面域的读操作响应体（出参）。
//
// 与宿主机终端（[terminal] 段）同口径：桌面等价于「坐在物理机前」，
// 其访问准入复用终端白名单，因此准入信息直接复用 model/ssh 的
// TerminalAccessInfo，避免出现两份白名单视图。
package desktop

// Check 单项环境自检结果（前端按 key 渲染状态卡片）。
type Check struct {
	Key     string `json:"key"`            // 检查项标识（system / display / vnc / guacd / link）
	Label   string `json:"label"`          // 检查项名称
	Status  string `json:"status"`         // 结果（ok / warn / fail）
	Message string `json:"message"`        // 结果说明
	Hint    string `json:"hint,omitempty"` // 失败时的可执行修复提示
}

// StatusResult 远程桌面环境自检响应（GET /desktop/status）。
type StatusResult struct {
	Enabled     bool   `json:"enabled"`      // 配置是否启用（[desktop] enabled）
	Available   bool   `json:"available"`    // 当前环境是否可建立桌面会话（全部检查通过）
	Display     string `json:"display"`      // 目标 X11 显示（如 :0）
	SessionType string `json:"session_type"` // 桌面会话类型（x11 / wayland / none）
	GuacdAddr   string `json:"guacd_addr"`   // 远程桌面网关地址（guacd）
	VNCAddr     string `json:"vnc_addr"`     // 屏幕采集地址（x11vnc，面板视角）
	// VNCAddrForGuacd guacd 视角的采集地址；与 VNCAddr 不同时说明两者跨 netns，
	// 页面据此提示「容器化的 guacd 只能连到这个地址」。
	VNCAddrForGuacd string  `json:"vnc_addr_for_guacd,omitempty"`
	Reason          string  `json:"reason,omitempty"` // 不可用时的汇总原因
	Checks          []Check `json:"checks"`           // 逐项自检结果
}

// TicketResult 一次性桌面连接票据响应（POST /desktop/ticket）。
type TicketResult struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}
