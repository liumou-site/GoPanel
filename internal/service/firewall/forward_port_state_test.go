package firewall

import (
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// TestClassifySrcPort 源端口状态判定：运行态 × 端口占用者 → 四种状态
func TestClassifySrcPort(t *testing.T) {
	cases := []struct {
		name     string
		running  bool
		occupant string
		occupied bool
		want     string
	}{
		{"规则在跑且由 socat 监听", true, `socat(pid 1234)`, true, firewalldata.SrcPortListening},
		{"规则在跑但端口被其他进程抢占", true, `nginx(pid 88)`, true, firewalldata.SrcPortConflict},
		{"规则在跑且占用者读不出来（权限不足）不误报冲突", true, unknownSocketOwner, true, firewalldata.SrcPortListening},
		{"规则在跑但端口没人监听", true, ``, false, firewalldata.SrcPortUnbound},
		{"规则未跑且端口空闲", false, ``, false, firewalldata.SrcPortIdle},
		{"规则未跑但端口被占用", false, `nginx(pid 88)`, true, firewalldata.SrcPortConflict},
		{"规则未跑且占用者未知仍算占用", false, unknownSocketOwner, true, firewalldata.SrcPortConflict},
	}
	for _, c := range cases {
		if got := classifySrcPort(c.running, c.occupant, c.occupied); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s：classifySrcPort(%v,%q,%v) = %q，期望 %q",
				c.name, c.running, c.occupant, c.occupied, got, c.want)
		}
	}
}

// TestIsSocatOwner 占用者识别：进程名大小写不敏感，其他进程一律不算本规则
func TestIsSocatOwner(t *testing.T) {
	for _, owner := range []string{`socat`, `Socat(pid 1)`, ` socat(pid 9)`} {
		if !isSocatOwner(owner) {
			t.Errorf("%q 应识别为本面板的 socat", owner)
		}
	}
	for _, owner := range []string{``, `nginx(pid 88)`, `node(pid 7)`} {
		if isSocatOwner(owner) {
			t.Errorf("%q 不应识别为 socat", owner)
		}
	}
}

// TestPortBindingsOccupant 监听快照：按「协议 + 端口」命中，占用者取预置映射（不读 /proc）
func TestPortBindingsOccupant(t *testing.T) {
	entries := []listenerEntry{
		{port: 8080, protocol: `tcp`, inode: `111`},
		{port: 5353, protocol: `udp`, inode: `222`},
	}
	b := newPortBindings(entries, map[string]string{
		`111`: `socat(pid 10)`,
		`222`: `nginx(pid 20)`,
	})
	if desc, ok := b.occupant(`tcp`, `8080`); !ok || strings.Compare(desc, `socat(pid 10)`) != 0 {
		t.Fatalf("tcp/8080 应命中 socat，实际 %q (ok=%v)", desc, ok)
	}
	if desc, ok := b.occupant(`UDP`, `5353`); !ok || strings.Compare(desc, `nginx(pid 20)`) != 0 {
		t.Fatalf("协议大小写不敏感：udp/5353 应命中 nginx，实际 %q (ok=%v)", desc, ok)
	}
	// 同端口不同协议不能串台（UDP 8080 没有监听）
	if _, ok := b.occupant(`udp`, `8080`); ok {
		t.Fatal("udp/8080 不应命中 tcp 的记录")
	}
	// 未监听端口 / 非法端口
	if _, ok := b.occupant(`tcp`, `9999`); ok {
		t.Fatal("未监听端口不应命中")
	}
	if _, ok := b.occupant(`tcp`, ``); ok {
		t.Fatal("空端口不应命中")
	}
}

// TestPortProbeCache 检测结果缓存：读写、缺失判定与删除清理
func TestPortProbeCache(t *testing.T) {
	var c portProbeCache
	if c.has(`rule-1`) {
		t.Fatal("空缓存不应命中")
	}
	c.put(`rule-1`, portProbeState{
		Status:    firewalldata.SrcPortConflict,
		Occupant:  `nginx(pid 88)`,
		CheckedAt: 1700000000,
	})
	if !c.has(`rule-1`) {
		t.Fatal("写入后应命中")
	}
	state, ok := c.get(`rule-1`)
	if !ok || strings.Compare(state.Status, firewalldata.SrcPortConflict) != 0 || strings.Compare(state.Occupant, `nginx(pid 88)`) != 0 {
		t.Fatalf("读取结果不符：%+v (ok=%v)", state, ok)
	}
	c.drop(`rule-1`)
	if c.has(`rule-1`) {
		t.Fatal("删除后不应命中")
	}
	// 删除不存在的条目不应 panic
	c.drop(`rule-404`)
}
