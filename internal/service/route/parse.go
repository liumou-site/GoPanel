// parse.go 路由表与策略路由的文本解析（纯函数，无外部依赖）。
//
// 数据来源统一为 iproute2 的机器可读输出：
//   - `ip -j route show table all`  路由表（JSON，字段稳定）
//   - `ip -j rule show`             策略路由（JSON）
//
// 解析与执行分离：解析为纯函数，可脱离宿主机环境用固定样例覆盖。
package route

import (
	"fmt"
	"strconv"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
)

// ipRoute 是 `ip -j route show` 的单个元素（只取面板用到的字段）。
type ipRoute struct {
	Dst      string   `json:"dst"`      // 目标网段，default 表示默认路由
	Gateway  string   `json:"gateway"`  // 下一跳
	Dev      string   `json:"dev"`      // 出口网卡
	PrefSrc  string   `json:"prefsrc"`  // 首选源地址
	Metric   int      `json:"metric"`   // 度量值
	Scope    string   `json:"scope"`    // 作用域
	Type     string   `json:"type"`     // 类型
	Protocol string   `json:"protocol"` // 来源协议
	Table    string   `json:"table"`    // 表名或表号
	Flags    []string `json:"flags"`    // 标志位
}

// ipRule 是 `ip -j rule show` 的单个元素。
type ipRule struct {
	Priority  int    `json:"priority"`           // 优先级
	Src       string `json:"src"`                // 源地址条件
	Dst       string `json:"dst"`                // 目标地址条件
	FwMark    string `json:"fwmark"`             // 防火墙标记条件
	Table     string `json:"table"`              // 查的表
	Action    string `json:"action"`             // 动作
	PrefixLen int    `json:"suppress_prefixlen"` // 前缀抑制长度（>0 即内核自动规则）
}

// buildRule 把 ip -j route 的元素转换为领域结构（family 由调用方给出）。
func buildRule(family, table string, in *ipRoute) *routedata.Rule {
	dst := strings.TrimSpace(in.Dst)
	if strings.Compare(dst, ``) == 0 {
		dst = `default`
	}
	rule := &routedata.Rule{
		Family:      family,
		Table:       normalizeTable(table, in.Table),
		Destination: dst,
		Gateway:     strings.TrimSpace(in.Gateway),
		Device:      strings.TrimSpace(in.Dev),
		Source:      strings.TrimSpace(in.PrefSrc),
		Metric:      in.Metric,
		Scope:       strings.TrimSpace(in.Scope),
		Type:        normalizeType(in.Type),
		Protocol:    strings.TrimSpace(in.Protocol),
	}
	rule.Managed = isManaged(rule)
	rule.Raw = describeRule(rule)
	rule.ID = ruleIdentity(rule)
	return rule
}

// normalizeTable 归一化表名：空 → main；纯数字表号还原为内置表名（只认 254=main、255=local）。
func normalizeTable(showTable, raw string) string {
	table := strings.TrimSpace(raw)
	if strings.Compare(table, ``) == 0 {
		table = strings.TrimSpace(showTable)
	}
	switch table {
	case ``, `254`:
		return routedata.TableMain
	case `255`:
		return routedata.TableLocal
	}
	return table
}

// normalizeType 归一化路由类型（空 = unicast，是默认类型）。
func normalizeType(t string) string {
	if v := strings.TrimSpace(t); strings.Compare(v, ``) != 0 {
		return v
	}
	return `unicast`
}

// isManaged 面板可管理的路由：主表 / 自定义表，排除 local 表与内核自动生成的条目。
//
// 判定理由：local 表由内核按本机地址自动维护，删掉会直接影响本机通信；
// 直连路由（scope link 且无网关）由内核在地址配置时生成，删掉也会立刻回来。
func isManaged(r *routedata.Rule) bool {
	if strings.Compare(r.Table, routedata.TableLocal) == 0 {
		return false
	}
	if strings.Compare(r.Scope, routedata.ScopeLink) == 0 && strings.Compare(r.Gateway, ``) == 0 {
		return false
	}
	if strings.Compare(r.Protocol, `kernel`) == 0 && strings.Compare(r.Scope, routedata.ScopeUniverse) == 0 && strings.Compare(r.Gateway, ``) == 0 {
		return false
	}
	return true
}

// describeRule 拼一行人类可读文本（前端「原始」列与排障日志复用）。
func describeRule(r *routedata.Rule) string {
	parts := []string{r.Destination}
	if strings.Compare(r.Gateway, ``) != 0 {
		parts = append(parts, `via `+r.Gateway)
	}
	if strings.Compare(r.Device, ``) != 0 {
		parts = append(parts, `dev `+r.Device)
	}
	if r.Metric > 0 {
		parts = append(parts, `metric `+strconv.Itoa(r.Metric))
	}
	return strings.Join(parts, ` `)
}

// ruleIdentity 计算稳定标识：同一条路由每次读取结果一致，便于前端定位。
func ruleIdentity(r *routedata.Rule) string {
	return strings.Join([]string{r.Family, r.Table, r.Destination, r.Gateway, r.Device}, `|`)
}

// buildPolicyRule 把 ip -j rule 的元素转换为领域结构。
func buildPolicyRule(family string, in *ipRule) *routedata.PolicyRule {
	pr := &routedata.PolicyRule{
		Priority: in.Priority,
		Family:   family,
		From:     defaultAll(in.Src),
		To:       defaultAll(in.Dst),
		FwMark:   strings.TrimSpace(in.FwMark),
		Table:    normalizeTable(``, in.Table),
		Action:   normalizeAction(in.Action),
		Suppress: in.PrefixLen > 0,
	}
	pr.ID = fmt.Sprintf(`%s|%d|%s|%s|%s`, pr.Family, pr.Priority, pr.From, pr.To, pr.Table)
	pr.Raw = describePolicyRule(pr)
	return pr
}

// defaultAll 空条件归一化为 all（ip rule 输出中条件缺省即不限）。
func defaultAll(v string) string {
	if s := strings.TrimSpace(v); strings.Compare(s, ``) != 0 {
		return s
	}
	return `all`
}

// normalizeAction 归一化策略动作（空 = lookup）。
func normalizeAction(a string) string {
	if v := strings.TrimSpace(a); strings.Compare(v, ``) != 0 {
		return v
	}
	return `lookup`
}

// describePolicyRule 拼一行策略路由的可读文本。
func describePolicyRule(r *routedata.PolicyRule) string {
	return fmt.Sprintf(`%d: from %s to %s %s %s`, r.Priority, r.From, r.To, r.Action, r.Table)
}
