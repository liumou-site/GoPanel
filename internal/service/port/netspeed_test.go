// netspeed_test.go 进程网速采集测试：ss 输出解析与采样差值速率计算。
package port

import (
	"math"
	"strings"
	"testing"
	"time"
)

const sampleSSOutput = `State   Recv-Q   Send-Q    Local Address:Port     Peer Address:Port    Process
ESTAB   0        0         10.0.0.5:22           10.0.0.1:50234       users:(("sshd",pid=812,fd=4))
	 cubic wscale:7,7 rto:364 rtt:147.5/73.75 ato:40 mss:1460 bytes_sent:181542 bytes_received:31244 retrans:0/2
ESTAB   0        0         10.0.0.5:443          10.0.0.9:51000       users:(("nginx",pid=900,fd=12))
	 cubic rtt:12/6 bytes_sent:1000 bytes_received:999999
ESTAB   0        0         10.0.0.5:3306         10.0.0.9:51001
	 cubic rtt:30/15 bytes_sent:500 bytes_received:700
`

func abs(v float64) float64 { return math.Abs(v) }

func TestParseSSOutput(t *testing.T) {
	conns := parseSSOutput(sampleSSOutput)
	if len(conns) != 3 {
		t.Fatalf("应解析出 3 个连接, got %d", len(conns))
	}
	first := conns[0]
	if strings.Compare(first.key, `10.0.0.5:22-10.0.0.1:50234`) != 0 {
		t.Fatalf("连接标识异常: %q", first.key)
	}
	if strings.Compare(first.process, `sshd`) != 0 || len(first.pids) != 1 || first.pids[0] != 812 {
		t.Fatalf("进程归属异常: %+v", first)
	}
	if first.sample.sent != 181542 || first.sample.recv != 31244 {
		t.Fatalf("字节计数异常: %+v", first.sample)
	}
	if strings.Compare(conns[2].process, ``) != 0 || conns[2].sample.sent != 500 {
		t.Fatalf("无 users 字段的连接应保留计数: %+v", conns[2])
	}
}

func TestNetSpeedDelta(t *testing.T) {
	nc := newNetSpeedCollector()
	// 绕过真实 ss 命令检测（纯逻辑测试，采样数据由 sampleFn 注入）
	nc.availableFn = func() bool { return true }
	batch1 := []speedConn{
		{key: `a-b`, process: `nginx`, pids: []int{900}, sample: speedSample{sent: 1000, recv: 2000}},
		{key: `c-d`, process: `mysql`, pids: []int{700}, sample: speedSample{sent: 500, recv: 500}},
	}
	nc.sampleFn = func() []speedConn { return batch1 }
	first := nc.collect()
	if !first.Available || len(first.List) != 0 {
		t.Fatalf("首次采样应无速率: %+v", first)
	}

	// 第二次采样：nginx 上传 +4000/下载 +8000；mysql 计数回退（连接复用）应按 0 计
	batch2 := []speedConn{
		{key: `a-b`, process: `nginx`, pids: []int{900}, sample: speedSample{sent: 5000, recv: 10000}},
		{key: `c-d`, process: `mysql`, pids: []int{700}, sample: speedSample{sent: 100, recv: 100}},
	}
	nc.sampleFn = func() []speedConn { return batch2 }
	nc.lastAt = time.Now().Add(-2 * time.Second) // 模拟 2 秒采样间隔
	nc.mu.Lock()
	nc.lastResult, nc.lastResultAt = nil, time.Time{}
	nc.mu.Unlock()
	second := nc.collect()
	if len(second.List) != 1 {
		t.Fatalf("应只有 nginx 有速率: %+v", second.List)
	}
	item := second.List[0]
	if item.PID != 900 || item.Conns != 1 {
		t.Fatalf("聚合结果异常: %+v", item)
	}
	// dt 为真实的 2 秒附近值，用容差断言
	const tolerance = 1.0
	if abs(item.Up-2000) > tolerance || abs(item.Down-4000) > tolerance {
		t.Fatalf("速率计算异常: up=%v down=%v, want 2000/4000", item.Up, item.Down)
	}
	if second.IntervalMs < 1500 {
		t.Fatalf("采样间隔异常: %v", second.IntervalMs)
	}
	if strings.Compare(second.List[0].Process, "nginx") != 0 {
		t.Fatalf("进程名异常: %q", second.List[0].Process)
	}
}

func TestNetSpeedCache(t *testing.T) {
	nc := newNetSpeedCollector()
	nc.availableFn = func() bool { return true }
	calls := 0
	nc.sampleFn = func() []speedConn { calls++; return nil }
	nc.collect()
	nc.collect() // 间隔不足，应命中缓存不再采样
	if calls != 1 {
		t.Fatalf("最小采样间隔内应复用缓存, 采样次数 = %d", calls)
	}
}
