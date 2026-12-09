// collect.go 路由表 / 策略路由 / 网卡的只读采集。
//
// 全部走 `ip -j`（JSON 输出）解析：字段名稳定，不受 iproute2 版本的中文/英文
// 文案差异影响；采集失败统一归一化为空列表 + 提示，不因单表异常影响整页。
package route

import (
	"encoding/json"
	"sort"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// List 查询路由表（family 为空表示 IPv4 + IPv6 全部；table 为空表示全部表）。
func (s *Service) List(family, table string) *routedata.ListResult {
	families := []string{`ipv4`, `ipv6`}
	if f := strings.TrimSpace(family); strings.Compare(f, ``) != 0 {
		families = []string{normalizeFamily(f)}
	}
	all := make([]*routedata.Rule, 0, 32)
	for _, fam := range families {
		all = append(all, s.listFamily(fam, table)...)
	}
	sortRules(all)
	return &routedata.ListResult{List: all, Total: len(all)}
}

// listFamily 采集单个地址族的全部路由表。
func (s *Service) listFamily(family, table string) []*routedata.Rule {
	out, err := s.exec().Output(`ip`, familyFlag(family), `-j`, `route`, `show`, `table`, `all`)
	if err != nil {
		logger.Warn(`读取路由表失败`, zap.String(`family`, family), zap.Error(err))
		return nil
	}
	parsed := parseRoutes(out)
	if t := strings.TrimSpace(table); strings.Compare(t, ``) != 0 {
		parsed = filterByTable(parsed, t)
	}
	for _, r := range parsed {
		r.Family = family
	}
	return parsed
}

// parseRoutes 解析 `ip -j route show table all` 输出。
// iproute2 在某些版本下会把多条同表路由合并为「一组」（外层数组嵌套），
// 因此兼容「对象数组」与「对象数组的数组」两种形态。
func parseRoutes(raw string) []*routedata.Rule {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 || strings.Compare(raw, `[]`) == 0 {
		return nil
	}
	var groups [][]ipRoute
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		// 单层形态：每个元素带 table 字段
		var flat []ipRoute
		if err2 := json.Unmarshal([]byte(raw), &flat); err2 != nil {
			logger.Warn(`解析路由表输出失败`, zap.Error(err2))
			return nil
		}
		out := make([]*routedata.Rule, 0, len(flat))
		for i := range flat {
			item := flat[i]
			out = append(out, buildRule(``, ``, &item))
		}
		return out
	}
	// 分组形态：外层每组共享一个 table
	var withTable []struct {
		Table string `json:"table"`
	}
	_ = json.Unmarshal([]byte(raw), &withTable)
	out := make([]*routedata.Rule, 0, 32)
	for gi, group := range groups {
		table := ``
		if gi < len(withTable) {
			table = withTable[gi].Table
		}
		for i := range group {
			item := group[i]
			out = append(out, buildRule(``, table, &item))
		}
	}
	return out
}

// filterByTable 按表名或表号过滤。
func filterByTable(list []*routedata.Rule, table string) []*routedata.Rule {
	want := normalizeTable(``, table)
	out := make([]*routedata.Rule, 0, len(list))
	for _, r := range list {
		if strings.Compare(r.Table, want) == 0 || strings.Compare(r.Table, table) == 0 {
			out = append(out, r)
		}
	}
	return out
}

// Policies 查询策略路由（family 为空表示全部）。
func (s *Service) Policies(family string) *routedata.PolicyListResult {
	families := []string{`ipv4`, `ipv6`}
	if f := strings.TrimSpace(family); strings.Compare(f, ``) != 0 {
		families = []string{normalizeFamily(f)}
	}
	all := make([]*routedata.PolicyRule, 0, 8)
	for _, fam := range families {
		out, err := s.exec().Output(`ip`, familyFlag(fam), `-j`, `rule`, `show`)
		if err != nil {
			logger.Warn(`读取策略路由失败`, zap.String(`family`, fam), zap.Error(err))
			continue
		}
		all = append(all, parsePolicyRules(fam, out)...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Priority != all[j].Priority {
			return all[i].Priority < all[j].Priority
		}
		return all[i].Family < all[j].Family
	})
	return &routedata.PolicyListResult{List: all, Total: len(all)}
}

// parsePolicyRules 解析 `ip -j rule show` 输出（兼容单层与分组两种形态）。
func parsePolicyRules(family, raw string) []*routedata.PolicyRule {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 || strings.Compare(raw, `[]`) == 0 {
		return nil
	}
	items := unmarshalRules(raw)
	out := make([]*routedata.PolicyRule, 0, len(items))
	for i := range items {
		item := items[i]
		if item.PrefixLen > 0 {
			// 内核自动生成的前缀抑制规则不展示（如 docker / k8s 注入的
			// `from all suppress_prefixlen` 项）：它们是内核内部机制，
			// 删不得，也不需要用户感知。
			continue
		}
		out = append(out, buildPolicyRule(family, &item))
	}
	return out
}

// unmarshalRules 兼容单层 / 分组两种 JSON 形态，展平为 ipRule 列表。
func unmarshalRules(raw string) []ipRule {
	var flat []ipRule
	if err := json.Unmarshal([]byte(raw), &flat); err == nil {
		return flat
	}
	var groups [][]ipRule
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		return nil
	}
	out := make([]ipRule, 0, 8)
	for _, group := range groups {
		out = append(out, group...)
	}
	return out
}
