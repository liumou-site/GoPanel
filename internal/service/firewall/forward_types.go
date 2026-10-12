// forward_types.go 端口转发的后端管理器接口与公共常量。
package firewall

import (
	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// 转发规则在 iptables/nftables 中的统一标记前缀，
// 同一转发的配套规则（prerouting/output/postrouting）携带相同 token，
// 便于精确识别、关联删除与排障。
const forwardMarkPrefix = `gpfwd:`

// ForwardManager 端口转发后端管理器（iptables / nftables）。
type ForwardManager interface {
	// Kind 后端类型
	Kind() Backend
	// Present 后端命令是否存在且可读写
	Present() bool
	// Ensured 转发规则结构是否已初始化并绑定
	Ensured() bool
	// Ensure 初始化并绑定转发规则结构（幂等）
	Ensure() error
	// List 查询转发规则列表
	List() ([]*firewalldata.PortForward, error)
	// Add 新增一条转发规则（local=true 转发到本机）
	Add(opt *firewalldata.PortForwardOption, local bool) error
	// Remove 删除一条转发规则及其配套规则
	Remove(f *firewalldata.PortForward) error
	// Persist 持久化规则（重启后不丢失）
	Persist() error
}
