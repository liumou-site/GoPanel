// Params.go 防火墙域的内部传参（函数之间调用使用）。
// 规则结构 Rule 见 model.go；状态/环境/实现选项作为出参见 Responses.go。
package firewall

// RuntimeUpdate 端口转发运行态回写参数（启停 / 恢复 / 清理 unit 时使用）。
//
// 只覆盖运行态列，不碰配置五要素——避免并发编辑的配置被运行态更新覆盖。
type RuntimeUpdate struct {
	Uuid        string // 规则 uuid
	Enabled     bool   // 启停状态
	PID         int    // 兜底模式进程 pid（0=未运行）
	LastError   string // 最近一次失败原因（空=正常）
	UnitName    string // systemd unit 名
	PersistMode string // 恢复方式 systemd / panel
}
