// parse_test.go 路由 / 策略路由解析与入参校验的纯函数测试。
package route

import (
	"strings"
	"testing"

	routedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/route"
)

// 样例取自真实 `ip -j route show table all` 输出（分组形态，每组共享 table）。
const routeSample = `[
  [
    {"dst":"default","gateway":"192.168.1.1","dev":"eth0","protocol":"dhcp","metric":100,"table":"main"},
    {"dst":"192.168.1.0/24","dev":"eth0","protocol":"kernel","scope":"link","prefsrc":"192.168.1.10"}
  ],
  [
    {"dst":"local","dev":"lo","type":"local","table":"local"}
  ]
]`

func TestParseRoutes(t *testing.T) {
	list := parseRoutes(routeSample)
	if len(list) != 3 {
		t.Fatalf("应解析出 3 条路由，实际 %d", len(list))
	}
	def := list[0]
	if def.Destination != `default` || def.Gateway != `192.168.1.1` || def.Device != `eth0` {
		t.Errorf("默认路由解析错误: %+v", def)
	}
	if def.Table != routedata.TableMain {
		t.Errorf("表名应归一化为 main，实际 %q", def.Table)
	}
	if !def.Managed {
		t.Errorf("默认路由应可管理: %+v", def)
	}
	if def.Metric != 100 {
		t.Errorf("度量值解析错误: %d", def.Metric)
	}

	linkRoute := list[1]
	if linkRoute.Scope != routedata.ScopeLink || linkRoute.Gateway != `` {
		t.Errorf("直连路由解析错误: %+v", linkRoute)
	}
	if linkRoute.Managed {
		t.Errorf("直连路由（scope link 无网关）不应可管理: %+v", linkRoute)
	}

	localRoute := list[2]
	if localRoute.Table != routedata.TableLocal {
		t.Errorf("local 表应归一化为 local，实际 %q", localRoute.Table)
	}
	if localRoute.Managed {
		t.Errorf("local 表路由不应可管理: %+v", localRoute)
	}
}

func TestParseRoutesFlatAndEmpty(t *testing.T) {
	if got := parseRoutes(``); got != nil {
		t.Errorf("空输出应返回 nil，实际 %+v", got)
	}
	if got := parseRoutes(`[]`); got != nil {
		t.Errorf("空数组应返回 nil，实际 %+v", got)
	}
	flat := `[{"dst":"10.0.0.0/8","gateway":"192.168.1.2","dev":"eth0","table":"100"}]`
	list := parseRoutes(flat)
	if len(list) != 1 {
		t.Fatalf("单层形态应解析出 1 条，实际 %d", len(list))
	}
	if list[0].Table != `100` {
		t.Errorf("自定义表号应保留，实际 %q", list[0].Table)
	}
}

func TestRuleIdentityStable(t *testing.T) {
	r := &routedata.Rule{Family: `ipv4`, Table: `main`, Destination: `default`, Gateway: `1.1.1.1`, Device: `eth0`}
	if first, second := ruleIdentity(r), ruleIdentity(r); first != second {
		t.Errorf("标识应稳定: %q != %q", first, second)
	}
	if !strings.Contains(ruleIdentity(r), `default`) {
		t.Errorf("标识应包含目标网段: %q", ruleIdentity(r))
	}
}

const ruleSample = `[
  {"priority":0,"src":"all","fwmark":"0x1","table":"local"},
  {"priority":100,"src":"192.168.2.0/24","table":"custom"},
  {"priority":32766,"src":"all","table":"main"}
]`

func TestParsePolicyRules(t *testing.T) {
	list := parsePolicyRules(`ipv4`, ruleSample)
	// suppress_prefixlen 缺省（=0）表示普通用户规则，应展示；
	// 断言条数与关键字段，避免把「不限」条件丢成空串。
	if len(list) != 3 {
		t.Fatalf("应解析出 3 条策略路由，实际 %d", len(list))
	}
	if list[0].From != `all` || list[0].To != `all` {
		t.Errorf("缺省条件应归一化为 all: %+v", list[0])
	}
	if list[0].Table != routedata.TableLocal {
		t.Errorf("local 表解析错误: %q", list[0].Table)
	}
	if list[1].From != `192.168.2.0/24` || list[1].Table != `custom` {
		t.Errorf("源地址策略解析错误: %+v", list[1])
	}
	if list[2].Priority != 32766 || list[2].Action != `lookup` {
		t.Errorf("动作应默认 lookup: %+v", list[2])
	}
}

func TestParsePolicyRulesSuppress(t *testing.T) {
	raw := `[{"priority":0,"suppress_prefixlen":1,"table":"local"}]`
	if list := parsePolicyRules(`ipv4`, raw); len(list) != 0 {
		t.Errorf("内核前缀抑制规则不应展示，实际 %d 条", len(list))
	}
}
