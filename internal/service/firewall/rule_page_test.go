package firewall

import (
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// TestPageBounds 分页区间：首页 / 末页 / 超末页 / 不分页 / 空集
func TestPageBounds(t *testing.T) {
	cases := []struct {
		name               string
		page, size, tot    int
		wantStart, wantEnd int
	}{
		{"首页", 1, 20, 45, 0, 20},
		{"中间页", 2, 20, 45, 20, 40},
		{"末页不满", 3, 20, 45, 40, 45},
		{"超末页返回空", 4, 20, 45, 45, 45},
		{"不分页返回全部", 1, -1, 45, 0, 45},
		{"空集", 1, 20, 0, 0, 0},
		{"非法页码按首页", 0, 10, 5, 0, 5},
	}
	for _, c := range cases {
		start, end := pageBounds(c.page, c.size, c.tot)
		if start != c.wantStart || end != c.wantEnd {
			t.Errorf("%s：pageBounds(%d,%d,%d) = (%d,%d)，期望 (%d,%d)",
				c.name, c.page, c.size, c.tot, start, end, c.wantStart, c.wantEnd)
		}
	}
}

// TestPageQueryNormalize 分页参数规范化：page<1→1，size 0→默认，超上限收敛，负值保留「不分页」
func TestPageQueryNormalize(t *testing.T) {
	ruleQuery := &firewalldata.RulePageQuery{Page: 0, Size: 0}
	ruleQuery.Normalize()
	if ruleQuery.Page != 1 || ruleQuery.Size != firewalldata.DefaultPageSize {
		t.Fatalf("缺省值规范化错误：%+v", ruleQuery)
	}
	ruleQuery = &firewalldata.RulePageQuery{Page: -3, Size: -1}
	ruleQuery.Normalize()
	if ruleQuery.Page != 1 || ruleQuery.Size != -1 {
		t.Fatalf("不分页语义被破坏：%+v", ruleQuery)
	}
	ruleQuery = &firewalldata.RulePageQuery{Page: 2, Size: firewalldata.MaxPageSize + 100}
	ruleQuery.Normalize()
	if ruleQuery.Size != firewalldata.MaxPageSize {
		t.Fatalf("每页条数未收敛到上限：%d", ruleQuery.Size)
	}

	forwardQuery := &firewalldata.ForwardPageQuery{Page: 0, Size: 0}
	forwardQuery.Normalize()
	if forwardQuery.Page != 1 || forwardQuery.Size != firewalldata.DefaultPageSize {
		t.Fatalf("转发分页缺省值规范化错误：%+v", forwardQuery)
	}
}

// TestPaginateRulesDockerAndPaging Docker 剔除与分页的顺序：先剔除再切片，total 不含 Docker
func TestPaginateRulesDockerAndPaging(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Zone: `filter/INPUT`, Port: `22`},
		{Zone: `filter/DOCKER`, Port: `80`},
		{Zone: `filter/INPUT`, Port: `443`},
		{Zone: `nat/POSTROUTING`, Raw: `-A POSTROUTING -s 172.17.0.0/16 -j MASQUERADE`},
		{Zone: `filter/INPUT`, Port: `8080`},
	}

	// 不剔除 Docker：总数含 Docker 规则，第一页取前 2 条
	page := paginateRules(rules, &firewalldata.RulePageQuery{Page: 1, Size: 2})
	if page.Total != 5 || len(page.List) != 2 || page.DockerFiltered != 0 {
		t.Fatalf("未剔除 Docker 时分页结果错误：total=%d len=%d docker=%d",
			page.Total, len(page.List), page.DockerFiltered)
	}

	// 剔除 Docker 后：总数 3，第一页 2 条，第二页 1 条，且不含 Docker 规则
	page = paginateRules(rules, &firewalldata.RulePageQuery{Page: 1, Size: 2, ExcludeDocker: true})
	if page.Total != 3 || page.DockerFiltered != 2 || len(page.List) != 2 {
		t.Fatalf("剔除 Docker 后总数/条数错误：total=%d docker=%d len=%d",
			page.Total, page.DockerFiltered, len(page.List))
	}
	page = paginateRules(rules, &firewalldata.RulePageQuery{Page: 2, Size: 2, ExcludeDocker: true})
	if page.Total != 3 || len(page.List) != 1 || strings.Compare(page.List[0].Port, `8080`) != 0 {
		t.Fatalf("剔除 Docker 后第二页错误：total=%d list=%+v", page.Total, page.List)
	}

	// size<0：不分页返回全部
	page = paginateRules(rules, &firewalldata.RulePageQuery{Page: 1, Size: -1, ExcludeDocker: true})
	if page.Total != 3 || len(page.List) != 3 {
		t.Fatalf("不分页应返回全部非 Docker 规则：total=%d len=%d", page.Total, len(page.List))
	}
}

// TestPaginateRulesEmpty 无规则时返回空列表而不是 nil（前端按数组渲染）
func TestPaginateRulesEmpty(t *testing.T) {
	page := paginateRules(nil, &firewalldata.RulePageQuery{Page: 1, Size: 20})
	if page.Total != 0 || len(page.List) != 0 {
		t.Fatalf("空集分页结果错误：%+v", page)
	}
}
