// iptables_save.go 解析 iptables-save 输出：还原「表 → 链 → 规则」结构。
//
// iptables-save 的输出形如：
//
//	*nat
//	:PREROUTING ACCEPT [0:0]
//	:INPUT ACCEPT [0:0]
//	-A PREROUTING -p tcp -m tcp --dport 8080 -j DNAT --to-destination 10.0.0.2:80
//	COMMIT
//
// 「*表名」开始、「COMMIT」结束；「:链名 默认策略 [计数]」声明链（顺序即链定义顺序），
// 「-A 链名 ...」是按匹配顺序排列的规则。除 filter 表外，nat/mangle 表的规则
// 同样属于主机已有防火墙配置，需要一并展示。
package firewall

import (
	"sort"
	"strings"
)

// savedTable iptables-save 中单个表的解析结果
type savedTable struct {
	Name   string        // 表名（filter / nat / mangle / raw / security）
	Chains []*savedChain // 链列表（按展示顺序）
}

// savedChain 单个链的解析结果
type savedChain struct {
	Name    string   // 链名（INPUT / FORWARD / DOCKER / 自定义链）
	Policy  string   // 默认策略（仅内置链有，如 ACCEPT / DROP）
	Rules   []string // 规则原文（`-A 链名 ...` 形式），按匹配顺序
	Defined bool     // 是否由 `:链名 策略 [计数]` 显式声明
}

// parseIptablesSave 解析 iptables-save 输出为「表 → 链 → 规则」结构。
func parseIptablesSave(out string) []*savedTable {
	tables := make([]*savedTable, 0, len(netfilterTables))
	index := map[string]*savedTable{}
	chainIndex := map[string]map[string]*savedChain{}
	var current *savedTable

	// table 取当前表（未进入任何表区块时返回 nil，跳过其间的空行/注释）
	table := func() *savedTable { return current }

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`):
			continue
		case strings.HasPrefix(line, `*`):
			name := strings.TrimSpace(line[1:])
			current = &savedTable{Name: name}
			tables = append(tables, current)
			index[name] = current
			chainIndex[name] = map[string]*savedChain{}
		case strings.Compare(line, `COMMIT`) == 0:
			current = nil
		case strings.HasPrefix(line, `:`):
			t := table()
			if t == nil {
				continue
			}
			name, policy := parseSavedChainDecl(line)
			if strings.Compare(name, ``) == 0 {
				continue
			}
			chain := &savedChain{Name: name, Policy: policy, Defined: true}
			t.Chains = append(t.Chains, chain)
			if chainIndex[t.Name] == nil {
				chainIndex[t.Name] = map[string]*savedChain{}
			}
			chainIndex[t.Name][name] = chain
		case strings.HasPrefix(line, `-A `):
			t := table()
			if t == nil {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			chain := chainOf(t, chainIndex[t.Name], fields[1])
			chain.Rules = append(chain.Rules, line)
		}
	}
	for _, table := range tables {
		sortSavedChains(table.Chains)
	}
	return tables
}

// iptablesBuiltinOrder 各表内置链的展示顺序（与 iptables -L 表头一致）
var iptablesBuiltinOrder = []string{`PREROUTING`, `INPUT`, `FORWARD`, `OUTPUT`, `POSTROUTING`}

// sortSavedChains 把内置链提到前面并保持其常规顺序，自定义链按出现顺序跟随其后。
// 只为展示友好：规则顺序本身不受影响，删除仍按各链内的原始序号定位。
func sortSavedChains(chains []*savedChain) {
	rank := map[string]int{}
	for i, name := range iptablesBuiltinOrder {
		rank[name] = i + 1
	}
	sort.SliceStable(chains, func(i, j int) bool {
		ri, rj := rank[chains[i].Name], rank[chains[j].Name]
		if ri == 0 || rj == 0 {
			return false
		}
		return ri < rj
	})
}

// parseSavedChainDecl 解析 `:PREROUTING ACCEPT [0:0]` 形式的链声明。
func parseSavedChainDecl(line string) (name, policy string) {
	fields := strings.Fields(strings.TrimPrefix(line, `:`))
	if len(fields) == 0 {
		return ``, ``
	}
	name = fields[0]
	if len(fields) > 1 {
		policy = strings.ToUpper(fields[1])
	}
	return name, policy
}

// chainOf 取链（未声明过的链按首次出现顺序补建，兼容自定义链）
func chainOf(table *savedTable, index map[string]*savedChain, name string) *savedChain {
	if index == nil {
		index = map[string]*savedChain{}
	}
	if chain, ok := index[name]; ok {
		return chain
	}
	chain := &savedChain{Name: name}
	index[name] = chain
	table.Chains = append(table.Chains, chain)
	return chain
}
