package upstream

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// 上游节点：dial 地址拼装（纯函数，无网络/数据库）。

func TestNodeDial(t *testing.T) {
	cases := []struct {
		name string
		node upstreamdata.Node
		want string
	}{
		{`常规地址`, upstreamdata.Node{Address: `10.0.0.1`, Port: 8080}, `10.0.0.1:8080`},
		{`域名`, upstreamdata.Node{Address: `web.local`, Port: 80}, `web.local:80`},
		{`空地址`, upstreamdata.Node{Address: ` `, Port: 8080}, ``},
		{`已带端口`, upstreamdata.Node{Address: `10.0.0.1:9090`, Port: 8080}, `10.0.0.1:9090`},
		{`unix 套接字`, upstreamdata.Node{Address: `unix:/run/app.sock`, Port: 0}, `unix:/run/app.sock`},
		{`变量形式`, upstreamdata.Node{Address: `$UPSTREAM`, Port: 0}, `$UPSTREAM`},
		{`端口为 0`, upstreamdata.Node{Address: `10.0.0.1`, Port: 0}, `10.0.0.1`},
		{`IPv6`, upstreamdata.Node{Address: `::1`, Port: 80}, `[::1]:80`},
	}
	for _, tc := range cases {
		if got := tc.node.Dial(); strings.Compare(got, tc.want) != 0 {
			t.Errorf(`%s: Dial() = %q, want %q`, tc.name, got, tc.want)
		}
	}
}

func TestNodeApplyDefaults(t *testing.T) {
	m := &upstreamdata.Node{}
	m.ApplyDefaults()
	if !m.Status.IsEnabled() || m.Online != enum.OnlineOff {
		t.Fatalf(`节点默认值不符: %+v`, m)
	}
	bind := &upstreamdata.NodeBind{Weight: 0, Backup: ``}
	bind.ApplyDefaults()
	if bind.Weight != 1 || bind.Backup != enum.Off {
		t.Fatalf(`绑定默认值不符: %+v`, bind)
	}
}
