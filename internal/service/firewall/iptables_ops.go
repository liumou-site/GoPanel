// iptables_ops.go iptables 后端规则增删与启停。
package firewall

import (
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou.site/GoPanel/internal/model/firewall"
)

// Add 追加规则到 INPUT / OUTPUT 链（filter 表）
func (b *iptablesBackend) Add(opt *CreateRuleOption) error {
	chain := `INPUT`
	if Direction(opt.Direction) == DirectionOut {
		chain = `OUTPUT`
	}
	args := buildIptablesArgs(chain, opt)
	if args == nil {
		return ErrInvalidInput
	}
	_, err := b.runner.Output(`iptables`, args...)
	return err
}

// buildIptablesArgs 组装 iptables 追加规则参数
func buildIptablesArgs(chain string, opt *CreateRuleOption) []string {
	args := []string{`-A`, chain}
	if opt.Protocol != `` && opt.Protocol != `any` {
		args = append(args, `-p`, opt.Protocol)
	}
	if opt.Source != `` {
		args = append(args, `-s`, opt.Source)
	}
	if opt.Dest != `` {
		args = append(args, `-d`, opt.Dest)
	}
	if len(args) <= 2 {
		return nil
	}
	if opt.Port != `` {
		args = append(args, `--dport`, opt.Port)
	}
	return append(args, `-j`, iptablesTarget(opt.Action))
}

// iptablesTarget 动作 → iptables 目标
func iptablesTarget(action string) string {
	switch Action(action) {
	case ActionDeny:
		return `DROP`
	case ActionReject:
		return `REJECT`
	default:
		return `ACCEPT`
	}
}

// Remove 按表 + 链 + 序号删除规则
func (b *iptablesBackend) Remove(rule *firewalldata.Rule) error {
	table, chain, number, ok := splitIptablesID(rule)
	if !ok || number <= 0 {
		return ErrInvalidRuleID
	}
	_, err := b.runner.Output(`iptables`, `-t`, table, `-D`, chain, strconv.Itoa(number))
	return err
}

// splitIptablesID 从规则标识解析表/链/序号（`表|链|序号`）。
// 兼容旧版 `链|序号` 形式（当时只读 filter 表）。
func splitIptablesID(rule *firewalldata.Rule) (table, chain string, number int, ok bool) {
	parts := strings.Split(rule.ID, `|`)
	switch len(parts) {
	case 3:
		number, err := strconv.Atoi(parts[2])
		if err != nil {
			return ``, ``, 0, false
		}
		return parts[0], parts[1], number, true
	case 2:
		number, err := strconv.Atoi(parts[1])
		if err != nil {
			return ``, ``, 0, false
		}
		table = `filter`
		if rule.Zone != `` {
			if idx := strings.Index(rule.Zone, `/`); idx >= 0 {
				table = rule.Zone[:idx]
			}
		}
		return table, parts[0], number, true
	default:
		return ``, ``, 0, false
	}
}

// Enable 持久化当前规则为开机生效（iptables 无独立服务）
func (b *iptablesBackend) Enable() error {
	for _, cmd := range [][]string{
		{`netfilter-persistent`, `save`},
		{`service`, `iptables`, `save`},
	} {
		if result, err := b.runner.Run(cmd[0], cmd[1:]...); err == nil && result.ExitCode == 0 {
			return nil
		}
	}
	const saveFallback = `mkdir -p /etc/iptables && iptables-save > /etc/iptables/rules.v4`
	if result, err := b.runner.Run(`sh`, `-c`, saveFallback); err == nil && result.ExitCode == 0 {
		return nil
	}
	return ErrNoPersistTool
}

// Disable 清空全部规则（等价于放行）
func (b *iptablesBackend) Disable() error {
	for _, chain := range []string{`INPUT`, `OUTPUT`, `FORWARD`} {
		if _, err := b.runner.Run(`iptables`, `-F`, chain); err != nil {
			return err
		}
	}
	return nil
}

// Restart 重新加载已持久化的规则
func (b *iptablesBackend) Restart() error {
	if result, err := b.runner.Run(`netfilter-persistent`, `reload`); err == nil && result.ExitCode == 0 {
		return nil
	}
	if result, err := b.runner.Run(`service`, `iptables`, `restart`); err == nil && result.ExitCode == 0 {
		return nil
	}
	return ErrNoPersistTool
}
