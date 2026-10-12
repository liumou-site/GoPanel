// nftables_ops.go nftables 后端规则增删与定位。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Add 新增规则（nft add rule）。
//
// nft 只有运行期规则：面板暂未代写 /etc/nftables.conf，因此请求持久化时
// 显式告警，避免用户以为规则已经能扛过重启。
func (b *nftablesBackend) Add(opt *CreateRuleOption) error {
	table := opt.Zone
	if table == `` {
		table = `filter/input`
	}
	family, chain := splitNftTable(table)
	expr := buildNftExpr(opt)
	args := []string{`add`, `rule`, family, chain, expr}
	if opt.Remark != `` {
		args = append(args, `comment`, quoteNft(opt.Remark))
	}
	if _, err := b.runner.RunLogged(`新增 nftables 规则`, `nft`, args...); err != nil {
		return err
	}
	if opt.Persist() {
		logger.Warn(`nftables 规则仅在运行期生效，面板未代写 /etc/nftables.conf`,
			zap.String(`port`, opt.Port), zap.String(`source`, opt.Source),
			zap.String(`hint`, `如需开机生效请执行 nft list ruleset > /etc/nftables.conf`))
	}
	return nil
}

// splitNftTable 拆分 "filter/input" 形式的表/链标识
func splitNftTable(table string) (family, chain string) {
	family = `inet`
	chain = `input`
	parts := strings.Split(strings.TrimSpace(table), `/`)
	switch len(parts) {
	case 1:
		if parts[0] != `` {
			chain = parts[0]
		}
	case 2:
		if parts[0] != `` {
			family = parts[0]
		}
		if parts[1] != `` {
			chain = parts[1]
		}
	}
	return family, chain
}

// buildNftExpr 组装 nft 规则表达式（协议 / 来源 / 目标 / 端口 + 动作）
func buildNftExpr(opt *CreateRuleOption) string {
	parts := make([]string, 0, 6)
	if opt.Protocol != `` && opt.Protocol != `any` {
		parts = append(parts, `meta l4proto `+opt.Protocol)
	}
	if opt.Source != `` {
		parts = append(parts, `ip saddr `+opt.Source)
	}
	if opt.Dest != `` {
		parts = append(parts, `ip daddr `+opt.Dest)
	}
	if opt.Port != `` {
		parts = append(parts, `th dport { `+opt.Port+` }`)
	}
	parts = append(parts, nftAction(opt.Action))
	return strings.Join(parts, ` `)
}

// nftAction 动作 → nft 关键字
func nftAction(action string) string {
	switch Action(action) {
	case ActionDeny:
		return `drop`
	case ActionReject:
		return `reject`
	default:
		return `accept`
	}
}

// quoteNft 为 nft comment 字符串添加双引号并转义内部引号
func quoteNft(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// Remove 按句柄删除规则
func (b *nftablesBackend) Remove(rule *firewalldata.Rule) error {
	family, chain := nftLocation(rule)
	handle := nftHandle(rule)
	if handle == `` {
		return ErrInvalidRuleID
	}
	_, err := b.runner.Output(`nft`, `delete`, `rule`, family, chain, `handle`, handle)
	return err
}

// nftLocation 从规则的 Zone 解析所属族与链。
// Zone 形如 family/table/chain（旧数据可能缺少 family 段）。
func nftLocation(rule *firewalldata.Rule) (family, chain string) {
	family, chain = `inet`, `input`
	zone := strings.Trim(rule.Zone, `/`)
	if zone == `` {
		return family, chain
	}
	parts := strings.Split(zone, `/`)
	switch len(parts) {
	case 1:
		chain = parts[0]
	case 2:
		if parts[0] != `` {
			family = parts[0]
		}
		if parts[1] != `` {
			chain = parts[1]
		}
	default:
		if parts[0] != `` {
			family = parts[0]
		}
		if parts[len(parts)-1] != `` {
			chain = parts[len(parts)-1]
		}
	}
	return family, chain
}

// nftHandle 从规则 ID（表|链|句柄）中取出句柄
func nftHandle(rule *firewalldata.Rule) string {
	if idx := strings.LastIndex(rule.ID, `|`); idx >= 0 {
		return rule.ID[idx+1:]
	}
	return rule.ID
}

// Enable 启用 nftables.service
func (b *nftablesBackend) Enable() error {
	_, err := b.runner.RunLogged(
		`启用 nftables.service`, `systemctl`, `enable`, `--now`, `nftables`,
	)
	return err
}

// Disable 停用 nftables.service
func (b *nftablesBackend) Disable() error {
	_, err := b.runner.RunLogged(
		`停用 nftables.service`, `systemctl`, `disable`, `--now`, `nftables`,
	)
	return err
}

// Restart 重启 nftables.service
func (b *nftablesBackend) Restart() error {
	_, err := b.runner.RunLogged(
		`重启 nftables.service`, `systemctl`, `restart`, `nftables`,
	)
	return err
}
