// iptables_ops.go iptables 后端规则增删与启停。
//
// 持久化口径（iptables 无独立服务，运行期规则与 /etc 下已保存的规则是两份）：
//   - 关闭防火墙：只清运行期规则 + 默认策略改 ACCEPT，**不动**已保存的规则，
//     否则「重新开启」恢复不出任何规则；
//   - 开启 / 重启：把已保存的规则加载回运行期；
//   - 新增规则：由调用方选择，默认持久化——下发运行期规则后立刻保存；
//     用户显式选「仅本次运行」时只下发运行期规则；
//   - 删除规则：删除后尽力保存一次，否则被删的规则会随持久化配置在重启后回来；
//     保存失败只告警（运行时确实已删除，报错会误导成「删除失败」）；
//   - 关闭防火墙：只清运行期规则 + 默认策略改 ACCEPT，**不动**已保存的规则，
//     否则「重新开启」恢复不出任何规则；
//   - 开启 / 重启：把已保存的规则加载回运行期。
package firewall

import (
	"fmt"
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Add 追加规则到 INPUT / OUTPUT 链（filter 表）。
//
// 持久化由调用方选择（opt.Persist()）：默认持久化——写完立刻把当前运行期规则
// 存进持久化配置，重启后仍在；用户显式选择「仅本次运行」时只下发运行期规则。
func (b *iptablesBackend) Add(opt *CreateRuleOption) error {
	chain := `INPUT`
	if Direction(opt.Direction) == DirectionOut {
		chain = `OUTPUT`
	}
	args := buildIptablesArgs(chain, opt)
	if args == nil {
		return ErrInvalidInput
	}
	if _, err := b.runner.RunLogged(`新增 iptables 规则`, `iptables`, args...); err != nil {
		return err
	}
	if !opt.Persist() {
		logger.Info(`新增 iptables 规则（仅本次运行，未写持久化配置）`,
			zap.String(`port`, opt.Port), zap.String(`source`, opt.Source))
		return nil
	}
	return b.persistRules()
}

// persistRules 把当前运行期规则写入持久化配置（依次尝试各持久化工具，末位兜底落盘）
func (b *iptablesBackend) persistRules() error {
	for _, cmd := range [][]string{
		{`netfilter-persistent`, `save`},
		{`service`, `iptables`, `save`},
	} {
		if _, err := b.runner.RunLogged(`保存 iptables 规则`, cmd[0], cmd[1:]...); err == nil {
			return nil
		}
	}
	const saveFallback = `mkdir -p /etc/iptables && iptables-save > /etc/iptables/rules.v4`
	if _, err := b.runner.RunLogged(`保存 iptables 规则（写入 /etc/iptables/rules.v4）`,
		`sh`, `-c`, saveFallback); err == nil {
		return nil
	}
	return ErrPersistFailed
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

// Remove 按表 + 链 + 序号删除规则，并尽力把删除结果同步进持久化配置。
//
// 若只删运行期，规则会随持久化配置在下次重启后回来——用户看到的是「删了又出现」。
// 保存失败只告警：运行时确实已经删除，此时报错会被误读成「删除失败」。
func (b *iptablesBackend) Remove(rule *firewalldata.Rule) error {
	table, chain, number, ok := splitIptablesID(rule)
	if !ok || number <= 0 {
		return ErrInvalidRuleID
	}
	if _, err := b.runner.RunLogged(`删除 iptables 规则`,
		`iptables`, `-t`, table, `-D`, chain, strconv.Itoa(number)); err != nil {
		return err
	}
	if err := b.persistRules(); err != nil {
		logger.Warn(`删除规则已生效，但持久化配置同步失败（重启后该规则可能重新出现）`,
			zap.String(`id`, rule.ID), zap.Error(err))
	}
	return nil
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
