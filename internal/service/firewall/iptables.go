package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou.site/GoPanel/internal/model/firewall"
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
	// iptables 无独立服务，规则存在即视为生效；持久化由 iptables-persistent 等负责
	status.Enabled = true
	status.Running = true
	if b.ruleCount() == 0 {
		status.Message = `iptables 规则为空（未配置任何访问控制）`
	}
	return status
}

// ruleCount 统计规则条数（主机已有规则，含自定义链，不含本面板转发规则）
func (b *iptablesBackend) ruleCount() int {
	out, err := b.savedRuleset()
	if err != nil {
		return 0
	}
	total := 0
	for _, table := range parseIptablesSave(out) {
		for _, chain := range table.Chains {
			total += len(chain.Rules)
		}
	}
	return total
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
