// rule_page.go 规则列表分页。
//
// 为什么分页不写进 ListRules：规则体检（check.go 的 CheckRules）复用
// ListRules 做全量检查，分页一旦下沉到那里，体检就只会看第一页。
// 这里在其之上单独做「剔除 Docker 规则 → 切片」，ListRules 语义保持不变。
package firewall

import (
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// RulePage 规则列表分页结果。
type RulePage struct {
	List           []*firewalldata.Rule // 当前页规则
	Total          int                  // 分页前总数（已剔除 Docker 规则）
	DockerFiltered int                  // 被剔除的 Docker 自动规则条数
}

// ListRulesPage 分页查询规则列表（backend 为空表示当前探测到的实现）。
//
// page.ExcludeDocker 为真时先剔除 Docker 自动配置的规则再统计总数与切片，
// 保证「当前页条数 / 总数 / 已过滤条数」三者口径一致——若先分页后过滤，
// Docker 规则会占掉页内名额，total 也会失真。
func (s *FirewallService) ListRulesPage(
	backend string,
	q *RuleQuery,
	page *firewalldata.RulePageQuery,
) (*RulePage, error) {
	rules, err := s.ListRules(backend, q)
	if err != nil {
		return nil, err
	}
	return paginateRules(rules, page), nil
}

// paginateRules 对已按查询条件过滤的规则做「剔除 Docker → 分页」。
//
// 抽成纯函数便于单测：规则来源是宿主机命令输出，单测不便真实执行。
func paginateRules(rules []*firewalldata.Rule, page *firewalldata.RulePageQuery) *RulePage {
	query := &firewalldata.RulePageQuery{}
	if page != nil {
		*query = *page
	}
	query.Normalize()

	dockerFiltered := 0
	if query.ExcludeDocker {
		rules, dockerFiltered = excludeDockerRules(rules)
	}
	total := len(rules)
	start, end := pageBounds(query.Page, query.Size, total)
	var list []*firewalldata.Rule
	if rules != nil && start < end {
		list = rules[start:end]
	}
	return &RulePage{
		List:           list,
		Total:          total,
		DockerFiltered: dockerFiltered,
	}
}

// pageBounds 计算当前页的切片区间 [start, end)。
//
// size < 0 表示不分页（返回全部）；page 超出末页时返回空区间（由调用方
// 决定是否回退一页），这样接口语义与数据库 OFFSET/LIMIT 一致。
func pageBounds(page, size, total int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	if size < 0 {
		return 0, total
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * size
	if start >= total {
		return total, total
	}
	end := start + size
	if end > total {
		end = total
	}
	return start, end
}
