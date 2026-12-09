// status.go 规则生效状态：把「已生效」与「已配置未生效」区分开。
//
// 面板读到的规则来自两处，语义不同：
//   - 运行时规则：内核里真正在匹配流量的那份（iptables-save、ufw status、
//     nft list ruleset 的输出），改了立刻作用于流量；
//   - 持久化配置：重启后用来恢复规则的落盘配置（firewalld 的 --permanent、
//     iptables 的保存文件、nftables.service 加载的配置）。
//
// 两者会不一致：手工 `iptables -A` 加了规则但没保存，重启就没了；
// firewalld 写了永久规则而运行时没同步；防火墙服务本身没跑起来，
// 规则表再完整也不拦流量。列表把这件事显式标出来，
// 用户才知道「我加的这条规则到底管不管用」。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// RuleStatus 单条规则的生效状态判定结果。
type RuleStatus struct {
	// Status 展示状态：active（已生效） / configured（已配置未生效）
	Status string
	// Note 该状态的一句话说明（列表上悬浮提示）
	Note string
}

// 状态说明文案（各实现统一口径，差异只在「配置存哪」）
const (
	noteRuntimeActive = `规则已进入内核，当前流量按此规则匹配`
	notePermanentOnly = `规则已写入持久化配置，但运行时尚未生效；重启后才会按此规则匹配`
	noteServiceOff    = `防火墙服务未启用，规则已配置，但当前不拦截任何流量`
)

// runtimeActive 是否属于运行时规则：非永久规则即当前生效的规则；
// 标记为永久的规则属于落盘配置，是否已在运行时生效由比对结论决定。
func runtimeActive(r *firewalldata.Rule) bool {
	return r != nil && !r.Permanent
}

// persistedOnly 是否「只写了配置、运行时还没有」。
//
// 需要持久化与运行时两份清单都能读到才有结论：任一为 nil 说明该实现
// 没有这个区分（或读不到），此时不臆断「未生效」，按已生效展示。
func persistedOnly(r *firewalldata.Rule, persisted, runtime []*firewalldata.Rule) bool {
	if r == nil || persisted == nil || runtime == nil {
		return false
	}
	return runtimeActive(r) && inRuleset(r, persisted) && !inRuleset(r, runtime)
}

// inRuleset 规则是否出现在给定清单里（按语义指纹比对，与呈现字段无关）。
func inRuleset(target *firewalldata.Rule, rules []*firewalldata.Rule) bool {
	if target == nil {
		return false
	}
	key := ruleFingerprint(target)
	for _, r := range rules {
		if strings.Compare(ruleFingerprint(r), key) == 0 {
			return true
		}
	}
	return false
}

// ruleStatus 汇总单条规则的生效状态。
//
//   - svc 防火墙状态：未启用时规则再完整也不生效；可为 nil（不参与判断）
//   - persisted 持久化配置里的规则；nil 表示该实现无此概念或读不到
//   - runtime 运行时规则；nil 表示读不到
func ruleStatus(svc *firewalldata.Status, r *firewalldata.Rule, persisted, runtime []*firewalldata.Rule) RuleStatus {
	if svc != nil && svc.Supported && !svc.Enabled {
		return RuleStatus{Status: firewalldata.RuleConfigured, Note: noteServiceOff}
	}
	if persistedOnly(r, persisted, runtime) {
		return RuleStatus{Status: firewalldata.RuleConfigured, Note: notePermanentOnly}
	}
	return RuleStatus{Status: firewalldata.RuleActive, Note: noteRuntimeActive}
}

// applyRuleStatus 就地补全规则列表的生效状态。
func applyRuleStatus(svc *firewalldata.Status, rules, persisted, runtime []*firewalldata.Rule) {
	for _, r := range rules {
		if r == nil {
			continue
		}
		st := ruleStatus(svc, r, persisted, runtime)
		r.Status = st.Status
		r.StatusNote = st.Note
	}
}

// 各实现的持久化配置读取：都属于「锦上添花」，读不到就返回 nil（不误判未生效）。

// persistedRules 读取当前实现的持久化配置所含规则；无此概念时返回 nil。
func (s *FirewallService) persistedRules(impl Manager) []*firewalldata.Rule {
	switch b := impl.(type) {
	case *firewalldBackend:
		out, err := b.runner.Output(b.cmd, `--permanent`, `--list-all-zones`)
		if err != nil {
			return nil
		}
		return parseFirewalldZones(out, true)
	case *iptablesBackend:
		// iptables 的保存文件与运行时规则可能不一致：手工 -A 加的规则
		// 不 save 就不在文件里，反之亦然。
		return b.iptablesPersisted()
	// nftables 无「配置 / 运行时」双份清单：`nft list ruleset` 与
	// nftables.service 加载的配置同源，新增规则直接进入规则集，
	// 是否需要持久化由 nftables.service 决定，故不做比对。
	default:
		// ufw / firewalld 的运行时与配置同源（ufw 的 rules 文件即其配置），
		// 无需额外读取，返回 nil 让状态判定按「已生效」处理。
		return nil
	}
}

// runtimeRules 读取当前实现的运行时规则（用于与持久化配置比对）。
func (s *FirewallService) runtimeRules(impl Manager) []*firewalldata.Rule {
	switch b := impl.(type) {
	case *firewalldBackend:
		out, err := b.runner.Output(b.cmd, `--list-all-zones`)
		if err != nil {
			return nil
		}
		return parseFirewalldZones(out, false)
	case *ufwBackend:
		out, err := b.runner.Output(`ufw`, `status`, `numbered`)
		if err != nil {
			return nil
		}
		return parseUfwRules(out)
	case *iptablesBackend:
		out, err := b.savedRuleset()
		if err != nil {
			return nil
		}
		return parseIptablesRuleset(out)
	default:
		return nil
	}
}

// iptablesPersisted 读取已保存的 iptables 规则（重启后恢复用的那份）。
// 与运行时规则共用同一套解析，避免两处口径漂移。
func (b *iptablesBackend) iptablesPersisted() []*firewalldata.Rule {
	for _, path := range []string{`/etc/iptables/rules.v4`, `/etc/sysconfig/iptables`} {
		if !b.runner.FileExists(path) {
			continue
		}
		out, err := b.runner.Output(`cat`, path)
		if err != nil {
			continue
		}
		if saved := parseIptablesRuleset(out); len(saved) > 0 {
			return saved
		}
	}
	return nil
}
