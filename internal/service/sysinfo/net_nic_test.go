// net_nic_test.go 按网卡采集的语义：/proc/net/dev 解析、单卡速率独立差分、
// 汇总与各网卡累计值一致。
package sysinfo

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// netDevLine 构造一行 /proc/net/dev 记录（接收字节在索引 0、发送字节在索引 8）
func netDevLine(name string, rx, tx uint64) string {
	return fmt.Sprintf(`%s: %d 0 0 0 0 0 0 0 %d 0 0 0 0 0 0 0`, name, rx, tx)
}

func TestParseNetCounters(t *testing.T) {
	lines := []string{
		`Inter-|   Receive                                                |  Transmit`,
		` face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed`,
		netDevLine(`lo`, 100, 200),
		netDevLine(`enp4s3`, 1000, 2000),
		netDevLine(`docker0`, 3000, 4000),
		`broken-line-without-colon`,
		`empty:`,
	}
	got := parseNetCounters(lines)
	if len(got) != 2 {
		t.Fatalf(`应解析出 2 块非回环网卡，实际 %d: %+v`, len(got), got)
	}
	if strings.Compare(got[0].name, `enp4s3`) != 0 || got[0].received != 1000 || got[0].sent != 2000 {
		t.Fatalf(`第一块网卡解析错误: %+v`, got[0])
	}
	if strings.Compare(got[1].name, `docker0`) != 0 || got[1].received != 3000 || got[1].sent != 4000 {
		t.Fatalf(`第二块网卡解析错误: %+v`, got[1])
	}
}

func TestCollectNICMetricsIndependentRates(t *testing.T) {
	now := time.Now()
	base := time.UnixMilli(now.UnixMilli())
	svc := &Service{nicSamples: map[string][]netCounterSample{
		`enp4s3`:  {{at: base.Add(-2 * time.Second), received: 1000, sent: 3000}},
		`docker0`: {{at: base.Add(-2 * time.Second), received: 5000, sent: 6000}},
	}}
	m := &Metrics{CollectedAt: now.UnixMilli()}
	svc.collectNICMetrics(m, []netCounter{
		{name: `enp4s3`, received: 5000, sent: 7000},  // 2 秒各涨 4000 → 2000 B/s
		{name: `docker0`, received: 5000, sent: 6000}, // 计数未变 → 0
		{name: `veth1`, received: 100, sent: 100},     // 首次基线 → 0
	})
	if len(m.NICs) != 3 {
		t.Fatalf(`应输出 3 块网卡，实际 %d`, len(m.NICs))
	}
	enp := m.NICs[0]
	if enp.Down != 2000 || enp.Up != 2000 {
		t.Fatalf(`enp4s3 速率 = down %f / up %f，期望 2000/2000`, enp.Down, enp.Up)
	}
	if enp.Virtual {
		t.Fatal(`enp4s3 不应标记为虚拟网卡`)
	}
	if docker := m.NICs[1]; docker.Down != 0 || docker.Up != 0 || !docker.Virtual {
		t.Fatalf(`docker0 指标错误: %+v`, docker)
	}
	if veth := m.NICs[2]; veth.Down != 0 || veth.Up != 0 || !veth.Virtual {
		t.Fatalf(`首次采样应建立基线且标记虚拟网卡: %+v`, veth)
	}
	if len(svc.nicSamples[`veth1`]) != 1 {
		t.Fatalf(`首次采样应归档基线，实际 %d 条`, len(svc.nicSamples[`veth1`]))
	}
}

func TestCollectNetworkAggregateMatchesNICs(t *testing.T) {
	svc := &Service{}
	m := &Metrics{CollectedAt: time.Now().UnixMilli()}
	svc.collectNetwork(m)
	if len(m.NICs) == 0 {
		t.Skip(`当前环境没有可读的非回环网卡`)
	}
	var rx, tx uint64
	for _, nic := range m.NICs {
		rx += nic.Received
		tx += nic.Sent
	}
	if m.NetReceived != rx || m.NetSent != tx {
		t.Fatalf(`汇总流量与各网卡合计不一致: 汇总 %d/%d, 合计 %d/%d`, m.NetReceived, m.NetSent, rx, tx)
	}
}
