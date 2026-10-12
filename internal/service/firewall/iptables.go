package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// iptablesBackend iptables 实现
//
// 规则来源为 `iptables-save`：它把**全部表**（filter / nat / mangle / raw /
// security）与**全部链**（含用户自建链）按「表 → 链 → 规则」的层级原样输出，
// 是主机已有规则最完整、最稳定的读取方式；规则顺序即匹配顺序，
// 与 `iptables -L` 的表头文本相比不受列宽换行影响，也无需猜测字段个数。
//
// 本面板自身的端口转发规则（nat 表 GOPANEL_FWD 链及其配套规则）由
// 「端口转发」页签负责展示，这里一律排除，避免同一份规则在面板里出现两遍。
type iptablesBackend struct {
	runner *Runner // 命令执行器
}

func newIptables(runner *Runner) *iptablesBackend {
	return &iptablesBackend{runner: runner}
}

// Kind 实现类型
func (b *iptablesBackend) Kind() Backend { return BackendIptables }

// probe 探测 iptables 状态
func (b *iptablesBackend) probe() *firewalldata.Status {
	if !b.runner.Exists(`iptables`) {
		return nil
	}
	status := &firewalldata.Status{Supported: true}
	if out, err := b.runner.Output(`iptables`, `--version`); err == nil {
		status.Version = strings.TrimSpace(out)
	}
	if _, err := b.runner.Output(`iptables`, `-S`); err != nil {
		status.Message = `iptables 无法读取规则，请确认以 root 运行`
		return status
	}
	// iptables 无独立服务，「命令可用」不等于「正在拦截流量」：
	// 只有存在丢弃/拒绝规则，或内置链默认策略不是 ACCEPT，才算已启用。
	// 若按命令可用判定，面板执行「关闭防火墙」（清空规则）之后状态仍是已启用，
	// 用户看到的就是「关闭没生效」。
	status.Running = true
	out, err := b.savedRuleset()
	if err != nil {
		status.Message = `iptables 规则集读取失败：` + err.Error()
		return status
	}
	var ruleTotal int
	status.Enabled, ruleTotal = rulesetState(out)
	if !status.Enabled {
		status.Message = fmt.Sprintf(`iptables 未拦截任何流量（规则 %d 条，默认策略均为放行）`, ruleTotal)
	}
	return status
}

// rulesetState 一次解析得出「是否存在实际拦截」与「规则条数」。
//
// 拦截判定：任一内置链默认策略为 DROP/REJECT，或任一规则的目标为 DROP/REJECT。
// 全 ACCEPT 的空规则集（面板关闭防火墙后的状态）返回 false——
// 关闭防火墙必须让状态回到「未启用」，否则界面永远显示已启用。
func rulesetState(out string) (filtering bool, rules int) {
	for _, table := range parseIptablesSave(out) {
		for _, chain := range table.Chains {
			rules += len(chain.Rules)
			if isBlockingPolicy(chain.Policy) {
				filtering = true
			}
			for _, rule := range chain.Rules {
				if isBlockingRule(rule) {
					filtering = true
				}
			}
		}
	}
	return filtering, rules
}

// isBlockingPolicy 内置链默认策略是否拦截（自定义链策略为 `-`，不拦）
func isBlockingPolicy(policy string) bool {
	switch strings.ToUpper(strings.TrimSpace(policy)) {
	case `DROP`, `REJECT`:
		return true
	default:
		return false
	}
}

// isBlockingRule 规则目标是否为丢弃/拒绝（-j DROP / -j REJECT，含跳进自定义链后的丢弃）
func isBlockingRule(line string) bool {
	fields := strings.Fields(line)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] != `-j` && fields[i] != `--jump` {
			continue
		}
		switch strings.ToUpper(fields[i+1]) {
		case `DROP`, `REJECT`:
			return true
		}
	}
	return false
}

// savedRuleset 读取主机全量规则集（iptables-save 输出）。
//
// 优先使用 iptables-save；个别精简系统只装了 iptables 命令本体，
// 此时回退 `iptables -S -t <table>`（无 -t 只输出 filter 表，覆盖面更小，仅兜底）。
func (b *iptablesBackend) savedRuleset() (string, error) {
	if b.runner.Exists(`iptables-save`) {
		return b.runner.Output(`iptables-save`)
	}
	return b.runner.Output(`iptables`, `-S`)
}

// netfilterTables 常规读取的表（按 iptables-save 的惯例顺序排列）
var netfilterTables = []string{`filter`, `nat`, `mangle`, `raw`, `security`}

// List 查询主机已有规则列表（全表全链，排除本面板端口转发规则）
func (b *iptablesBackend) List(q *RuleQuery) ([]*firewalldata.Rule, error) {
	out, err := b.savedRuleset()
	if err != nil {
		return nil, err
	}
	return filterRules(parseIptablesRuleset(out), q), nil
}

// isPanelForwardChain 是否为本面板端口转发专用链（nat 表 GOPANEL_FWD）
func isPanelForwardChain(table, chain string) bool {
	return table == `nat` && chain == fwdIptChain
}

// isPanelForwardJump 是否为「跳转到本面板端口转发链」的规则。
// 这类规则本身没有匹配条件，只是把流量交给 GOPANEL_FWD，
// 真正的转发规则在「端口转发」页签展示，这里跳过避免重复。
func isPanelForwardJump(rule *firewalldata.Rule) bool {
	return strings.EqualFold(rule.Target, fwdIptChain)
}
