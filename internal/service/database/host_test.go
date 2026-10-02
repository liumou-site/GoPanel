package database

import "testing"

// TestServiceListening 端口监听只有在该服务确实安装时才算「可用」。
//
// 回归点：Redis 条目未安装，但容器里的 Valkey 占着 6379，此前仅凭端口可拨通
// 就给 Redis 标上「监听」，同一个实例在宿主机服务列表与实例列表里出现两行。
func TestServiceListening(t *testing.T) {
	open := func(int) bool { return true }
	closed := func(int) bool { return false }
	cases := []struct {
		name      string
		installed bool
		port      int
		probe     func(int) bool
		want      bool
	}{
		{"已安装且端口可拨通 → 监听", true, 6379, open, true},
		{"已安装但端口不通 → 不算监听", true, 6379, closed, false},
		{"未安装但端口被别的服务占用 → 不算监听", false, 6379, open, false},
		{"未安装且端口不通 → 不算监听", false, 6379, closed, false},
		{"无默认端口 → 不算监听", true, 0, open, false},
	}
	for _, c := range cases {
		if got := serviceListening(c.installed, c.port, c.probe); got != c.want {
			t.Errorf("%s：serviceListening(%v, %d) = %v，期望 %v",
				c.name, c.installed, c.port, got, c.want)
		}
	}
}

// TestServiceListeningSkipsProbeWhenNotInstalled 未安装时连端口探测都不该做，
// 否则「端口有人监听」的结论会被误当成自己的服务；
// 同时确认端口原样传给探测函数。
func TestServiceListeningSkipsProbeWhenNotInstalled(t *testing.T) {
	called := false
	if serviceListening(false, 6379, func(int) bool { called = true; return true }) {
		t.Error("未安装的服务不应判定为监听")
	}
	if called {
		t.Error("未安装的服务不应触发端口探测")
	}

	var got int
	serviceListening(true, 3306, func(port int) bool { got = port; return true })
	if got != 3306 {
		t.Fatalf("探测端口 = %d，期望 3306", got)
	}
}
