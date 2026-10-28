// net_speed_test.go 实时网速差值的语义：基线不足时不出数、跨实例取长间隔、
// 计数回退不出负数、快照容量有上限。
package sysinfo

import (
	"testing"
	"time"
)

// netMetricsAt 构造一份采集结果（只关心速率计算用到的采集时刻）
func netMetricsAt(offset time.Duration) *Metrics {
	return &Metrics{CollectedAt: time.Now().Add(offset).UnixMilli()}
}

// TestApplyNetRateNeedsBaseline 没有基线快照时不产生速率（也不展示噪声）。
func TestApplyNetRateNeedsBaseline(t *testing.T) {
	svc := &Service{}
	m := netMetricsAt(0)
	svc.applyNetRate(m, 1000, 2000)
	if m.NetDown != 0 || m.NetUp != 0 {
		t.Fatalf(`无基线应保持 0，实际 down=%f up=%f`, m.NetDown, m.NetUp)
	}
}

// TestApplyNetRateUsesLongestGap 基线取窗口内最早的一份，间隔过短的快照被跳过。
func TestApplyNetRateUsesLongestGap(t *testing.T) {
	now := time.Now()
	svc := &Service{netSamples: []netCounterSample{
		{at: now.Add(-10 * time.Millisecond), received: 9900, sent: 9900}, // 间隔过短，跳过
		{at: now.Add(-2 * time.Second), received: 1000, sent: 3000},       // 命中基线
	}}
	m := &Metrics{CollectedAt: now.UnixMilli()}
	svc.applyNetRate(m, 5000, 7000)

	// 2 秒内收 4000 字节 / 发 4000 字节 → 2000 字节每秒
	if got, want := m.NetDown, 2000.0; got < want*0.99 || got > want*1.01 {
		t.Fatalf(`下载速率 = %f，期望约 %f`, got, want)
	}
	if got, want := m.NetUp, 2000.0; got < want*0.99 || got > want*1.01 {
		t.Fatalf(`上传速率 = %f，期望约 %f`, got, want)
	}
}

// TestApplyNetRateCounterReset 计数回退（网卡重建）时按 0 处理，不给负数。
func TestApplyNetRateCounterReset(t *testing.T) {
	now := time.Now()
	svc := &Service{netSamples: []netCounterSample{
		{at: now.Add(-time.Second), received: 100000, sent: 100000},
	}}
	m := &Metrics{CollectedAt: now.UnixMilli()}
	svc.applyNetRate(m, 10, 20)
	if m.NetDown != 0 || m.NetUp != 0 {
		t.Fatalf(`计数回退应归零，实际 down=%f up=%f`, m.NetDown, m.NetUp)
	}
}

// TestApplyNetRateIgnoresStaleBaseline 超出窗口的旧基线不再参与差值。
func TestApplyNetRateIgnoresStaleBaseline(t *testing.T) {
	now := time.Now()
	svc := &Service{netSamples: []netCounterSample{
		{at: now.Add(-time.Minute), received: 0, sent: 0},
	}}
	m := &Metrics{CollectedAt: now.UnixMilli()}
	svc.applyNetRate(m, 1<<20, 1<<20)
	if m.NetDown != 0 || m.NetUp != 0 {
		t.Fatalf(`过期基线应被忽略，实际 down=%f up=%f`, m.NetDown, m.NetUp)
	}
}

// TestCollectNetworkSnapshotsBounded 每次采集归档一份快照，容量到顶后不再增长。
func TestCollectNetworkSnapshotsBounded(t *testing.T) {
	svc := &Service{}
	for i := 0; i < netRateSnapshots*3; i++ {
		m := netMetricsAt(0)
		svc.collectNetwork(m) // 真实读取 /proc/net/dev（非 Linux 环境下计数为 0，不影响容量断言）
	}
	if len(svc.netSamples) != netRateSnapshots {
		t.Fatalf(`快照数量应封顶在 %d，实际 %d`, netRateSnapshots, len(svc.netSamples))
	}
}

// TestMetricsReturnsCopy 每次采集都返回新结构体（速率算在副本上，不污染缓存）。
func TestMetricsReturnsCopy(t *testing.T) {
	svc := &Service{}
	first := svc.Metrics()
	second := svc.Metrics()
	if first == second {
		t.Fatal(`缓存命中时应返回副本，而不是同一指针`)
	}
	if first.NetReceived != second.NetReceived {
		t.Fatalf(`副本内容应与缓存一致: %d != %d`, first.NetReceived, second.NetReceived)
	}
}
