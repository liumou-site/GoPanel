// firewall.go 防火墙体检：有没有防火墙在跑、是不是真的开着。
//
// 面板已有防火墙管理域（internal/service/firewall），这里不重造探测逻辑，
// 直接复用它给出的 Status：那里的探测顺序（firewalld → ufw → nftables →
// iptables）与「已启用优先、退而取已安装」的取舍是既有口径，体检若另起
// 一套，迟早会出现「防火墙页说开着、体检说没开」的自相矛盾。
package systemcheck

import (
	"fmt"
	"strings"
)

// 防火墙实现的展示名（与 firewall 域保持一致）。
var firewallNames = map[string]string{
	`firewalld`: `firewalld`,
	`ufw`:       `ufw`,
	`nftables`:  `nftables`,
	`iptables`:  `iptables`,
}

// checkFirewall 生成防火墙相关体检项。
func checkFirewall(status *FirewallStatus) []*Item {
	if status == nil {
		return []*Item{{
			Category: CategoryFirewall,
			Level:    LevelInfo,
			Title:    `未能读取防火墙状态`,
			Detail:   `防火墙探测未返回结果，跳过此项检查`,
		}}
	}
	name := firewallNames[status.Backend]
	if strings.Compare(name, ``) == 0 {
		name = status.Backend
	}
	if status.Enabled {
		return []*Item{{
			Category: CategoryFirewall,
			Level:    LevelOK,
			Title:    fmt.Sprintf(`%s 已开启`, name),
			Detail:   firewallOKDetail(status),
			Target:   name,
		}}
	}
	advice := fmt.Sprintf(`启用 %s 并按需放行面板端口，避免把自己关在门外`, name)
	if strings.Compare(name, ``) == 0 {
		advice = `安装并启用一种防火墙（firewalld / ufw / nftables 任选其一）`
	}
	return []*Item{{
		Category: CategoryFirewall,
		Level:    LevelWarning,
		Title:    `防火墙未开启`,
		Detail:   firewallOffDetail(status),
		Target:   name,
		Advice:   advice,
	}}
}

// firewallOKDetail 已开启时的补充说明。
func firewallOKDetail(status *FirewallStatus) string {
	switch {
	case status.Running:
		return `防火墙服务处于运行状态，规则随服务生效`
	case !status.Supported:
		return `实现已在运行，但面板不支持管理其规则（可查看状态，改规则需手工操作）`
	default:
		return `实现处于启用状态`
	}
}

// firewallOffDetail 未开启时的现状描述。
func firewallOffDetail(status *FirewallStatus) string {
	switch {
	case strings.Compare(status.Backend, ``) == 0 || strings.Compare(status.Backend, `none`) == 0:
		return `未检测到可用的防火墙实现，宿主机端口目前完全暴露`
	case !status.Available:
		return fmt.Sprintf(`检测到 %s，但未处于启用状态`, status.Backend)
	default:
		return fmt.Sprintf(`当前实现为 %s，但未处于启用状态，端口暴露不受规则约束`, status.Backend)
	}
}
