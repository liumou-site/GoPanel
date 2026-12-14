// Responses.go 堡垒机域的读操作响应体（出参）。
package bastion

// ConnectTicket 连接终端票据响应。
// 票据一次性有效、短时效，用于浏览器 WebSocket 终端鉴权（WS 无法携带 Authorization 头）。
type ConnectTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据
	Name      string `json:"name"`       // 主机名称（终端页展示）
	ExpiresAt int64  `json:"expires_at"` // 过期时间（Unix 秒）
}

// GroupItem 堡垒机分组视图（含主机数）。
type GroupItem struct {
	Id    uint   `json:"id"`    // 主键ID
	Uuid  string `json:"uuid"`  // 全局标识
	Name  string `json:"name"`  // 名称
	Count int64  `json:"count"` // 数量
}

// GroupListResult 堡垒机分组列表响应。
type GroupListResult struct {
	List []*GroupItem `json:"list"` // 列表
}

// SecurityStatusResult 堡垒机安全码状态响应（GET /bastion/security）。
type SecurityStatusResult struct {
	Enabled  bool `json:"enabled"`  // 是否启用安全码
	HasCode  bool `json:"has_code"` // 是否已设置安全码
	Verified bool `json:"verified"` // 当前会话是否已校验通过
	Required bool `json:"required"` // 是否需要校验（启用且未通过）
}

// SecurityVerifiedResult 安全码校验响应（POST /bastion/security/verify）。
type SecurityVerifiedResult struct {
	Verified bool `json:"verified"` // 是否已验证
}

// CommandRuleListResult 命令规则列表响应。
type CommandRuleListResult struct {
	List []*CommandRule `json:"list"` // 规则列表
}

// SessionCommandListResult 会话命令流水响应。
type SessionCommandListResult struct {
	List []*CommandHit `json:"list"` // 命令记录（按时间正序）
}

// CommandRuleDeleteResult 命令规则删除响应。
type CommandRuleDeleteResult struct {
	Deleted bool `json:"deleted"` // 是否删除成功
}

// CommandRuleToggleResult 命令规则启停响应。
type CommandRuleToggleResult struct {
	Enable bool `json:"enable"` // 当前启用状态
}

// HostPassphraseResponse 主机托管凭据口令响应。
type HostPassphraseResponse struct {
	Passphrase string `json:"passphrase"` // 一次性口令
}
