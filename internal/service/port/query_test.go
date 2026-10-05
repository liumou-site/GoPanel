// query_test.go 端口列表组合筛选的单元测试。
package port

import "testing"

func TestFilterCombined(t *testing.T) {
	list := []*ListeningPort{
		{Port: 22, Protocol: `tcp`, Address: `0.0.0.0`, Expose: true, PID: 100, User: `root`, Firewall: fwAllowed, FirewallOK: true},
		{Port: 8080, Protocol: `tcp`, Address: `0.0.0.0`, Expose: true, PID: 0, User: ``, Firewall: fwUnknown},
		{Port: 53, Protocol: `udp`, Address: `127.0.0.1`, PID: 200, User: `systemd-resolve`, Firewall: fwDisabled},
	}
	cases := []struct {
		name  string
		query *Query
		want  []int // 期望命中的端口
	}{
		{name: `无条件返回全量`, query: &Query{}, want: []int{22, 8080, 53}},
		{name: `协议+暴露组合`, query: &Query{Protocol: `tcp`, Expose: `exposed`}, want: []int{22, 8080}},
		{name: `已放行`, query: &Query{Firewall: `ok`}, want: []int{22}},
		{name: `未放行`, query: &Query{Firewall: `unprotected`}, want: []int{8080, 53}},
		{name: `具体状态 disabled`, query: &Query{Firewall: `disabled`}, want: []int{53}},
		{name: `用户 root`, query: &Query{User: `ROOT`}, want: []int{22}},
		{name: `无进程`, query: &Query{User: `unowned`}, want: []int{8080}},
		{name: `用户+放行组合`, query: &Query{User: `root`, Firewall: `ok`}, want: []int{22}},
		{name: `用户+放行无交集`, query: &Query{User: `root`, Firewall: `unprotected`}, want: []int{}},
		{name: `关键字命中用户`, query: &Query{Keyword: `systemd`}, want: []int{53}},
		{name: `仅本机`, query: &Query{Expose: `local`}, want: []int{53}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Filter(list, tc.query)
			if len(got) != len(tc.want) {
				t.Fatalf(`Filter(%+v) 命中 %d 条，期望 %d 条`, tc.query, len(got), len(tc.want))
			}
			for i, item := range got {
				if item.Port != tc.want[i] {
					t.Fatalf(`Filter(%+v)[%d] = %d，期望 %d`, tc.query, i, item.Port, tc.want[i])
				}
			}
		})
	}
}

func TestFilterNilQuery(t *testing.T) {
	list := []*ListeningPort{{Port: 22, Protocol: `tcp`}}
	if got := Filter(list, nil); len(got) != 1 {
		t.Fatalf(`nil 查询条件应原样返回`)
	}
}
