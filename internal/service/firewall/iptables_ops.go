// iptables_ops.go iptables 后端规则增删与启停。
//
// 持久化口径（iptables 无独立服务，运行期规则与 /etc 下已保存的规则是两份）：
//   - 关闭防火墙：只清运行期规则 + 默认策略改 ACCEPT，**不动**已保存的规则，
//     否则「重新开启」恢复不出任何规则；
//   - 开启 / 重启：把已保存的规则加载回运行期；
//   - 新增 / 删除规则：目前只作用于运行期（handler 传的 Permanent 未在此落地），
//     即通过面板加的规则重启后会丢，属已知待补项。
package firewall

import (
	"fmt"
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou.site/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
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

// Enable 开启 iptables：重新加载已持久化的规则。
//
// iptables 没有独立服务，规则集本身就是开关，所以「开启」只能是把已保存的
// 规则集加载回来。这里**不能**用「保存当前运行期规则」来实现开启：
// 关闭防火墙后运行期规则为空，保存等于把已保存的规则清掉，
// 而流量依旧全部放行——就是「开启没生效」的另一种表现。
func (b *iptablesBackend) Enable() error {
	return b.reloadPersisted()
}

// Disable 关闭 iptables：内置链默认策略改回 ACCEPT 并清空规则（等价于放行）。
//
// 只清规则、不改默认策略时，默认策略为 DROP 的链照样丢包，「关闭」等于没生效，
// 所以两步都要做；且每步都走 RunLogged——退出码非零即返回错误，
// 不再出现「命令失败、接口却报操作成功」。
func (b *iptablesBackend) Disable() error {
	for _, chain := range []string{`INPUT`, `OUTPUT`, `FORWARD`} {
		if _, err := b.runner.RunLogged(
			`关闭防火墙：设置默认策略为放行`,
			`iptables`, `-P`, chain, `ACCEPT`,
		); err != nil {
			return fmt.Errorf(`设置 %s 链默认策略为 ACCEPT 失败：%w`, chain, err)
		}
	}
	for _, chain := range []string{`INPUT`, `OUTPUT`, `FORWARD`} {
		if _, err := b.runner.RunLogged(
			`关闭防火墙：清空规则`,
			`iptables`, `-F`, chain,
		); err != nil {
			return fmt.Errorf(`清空 %s 链失败：%w`, chain, err)
		}
	}
	// 持久化配置保持原样：运行期规则被清空后，它是这份规则集唯一的副本，
	// 覆盖掉就再也恢复不出来（重新开启依赖它）。
	logger.Info(`关闭防火墙完成（运行期规则已清空，已保存规则未改动，可重新开启恢复）`)
	return nil
}

// Restart 重新加载已持久化的规则（iptables 无独立服务，与开启同一动作）
func (b *iptablesBackend) Restart() error {
	return b.reloadPersisted()
}

// reloadPersisted 依次尝试各持久化工具的 reload，全部不可用时返回 ErrNoSavedRules
func (b *iptablesBackend) reloadPersisted() error {
	for _, cmd := range [][]string{
		{`netfilter-persistent`, `reload`},
		{`service`, `iptables`, `restart`},
		{`systemctl`, `restart`, `iptables`},
	} {
		if _, err := b.runner.RunLogged(`加载已保存的 iptables 规则`, cmd[0], cmd[1:]...); err == nil {
			return nil
		}
	}
	return ErrNoSavedRules
}
