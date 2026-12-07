// stats_net_test.go 容器网络累计计数与速率差分测试。
package container

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
)

// TestContainerNetTotals 多个网口的累计收发按总量汇总，无网口时为 0。
func TestContainerNetTotals(t *testing.T) {
	stats := &container.StatsResponse{Networks: map[string]container.NetworkStats{
		`eth0`: {RxBytes: 100, TxBytes: 40},
		`eth1`: {RxBytes: 20, TxBytes: 10},
	}}
	rx, tx := containerNetTotals(stats)
	if rx != 120 || tx != 50 {
		t.Fatalf(`累计网络计数 = rx %d tx %d，期望 120/50`, rx, tx)
	}
	if rx, tx := containerNetTotals(&container.StatsResponse{}); rx != 0 || tx != 0 {
		t.Fatalf(`无网络容器应为 0，实际 rx %d tx %d`, rx, tx)
	}
}

// TestNetRates 正常差分、计数器回绕、超窗与零时间间隔都不得产生异常速率。
func TestNetRates(t *testing.T) {
	at := time.Now()
	prev := containerNetSample{rx: 100, tx: 50, at: at}
	if rx, tx := netRates(prev, 300, 150, at.Add(2*time.Second)); rx != 100 || tx != 50 {
		t.Fatalf(`速率 = rx %v tx %v，期望 100/50`, rx, tx)
	}
	if rx, tx := netRates(prev, 90, 50, at.Add(2*time.Second)); rx != 0 || tx != 0 {
		t.Fatalf(`计数器回绕应归零，实际 rx %v tx %v`, rx, tx)
	}
	if rx, tx := netRates(prev, 300, 150, at.Add(maxNetRateWindow+time.Second)); rx != 0 || tx != 0 {
		t.Fatalf(`超窗样本应归零，实际 rx %v tx %v`, rx, tx)
	}
	if rx, tx := netRates(prev, 300, 150, at); rx != 0 || tx != 0 {
		t.Fatalf(`零间隔应归零，实际 rx %v tx %v`, rx, tx)
	}
}

// TestUpdateNetRateKeepsBaseline 首轮只建立基线，第二轮才产出速率。
func TestUpdateNetRateKeepsBaseline(t *testing.T) {
	s := &Service{}
	at := time.Now()
	if rx, tx := s.updateNetRate(`c1`, 100, 10, at); rx != 0 || tx != 0 {
		t.Fatalf(`首轮速率应为 0，实际 rx %v tx %v`, rx, tx)
	}
	if rx, tx := s.updateNetRate(`c1`, 1000, 110, at.Add(time.Second)); rx != 900 || tx != 100 {
		t.Fatalf(`次轮速率 = rx %v tx %v，期望 900/100`, rx, tx)
	}
}

// TestContainerStatsNetRateAcrossPolls 两次轮询之间按采样时间差计算实时速率，
// 首次只建立基线；累计计数仍原样返回。
func TestContainerStatsNetRateAcrossPolls(t *testing.T) {
	f := newFakeEngine(t)
	base := time.Now().Add(-time.Minute)
	var calls int
	f.handle(`GET`, `/containers/c-net/stats`, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		var stats container.StatsResponse
		stats.Read = base.Add(time.Duration(calls) * 2 * time.Second)
		stats.Networks = map[string]container.NetworkStats{
			`eth0`: {RxBytes: 1000 + uint64(calls)*2000, TxBytes: 500 + uint64(calls)*1000},
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_ = json.NewEncoder(w).Encode(stats)
	})
	s := &Service{}
	first, err := s.ContainerStats([]string{`c-net`})
	if err != nil || len(first) != 1 {
		t.Fatalf(`首次采样失败: rows=%v err=%v`, first, err)
	}
	if first[0].NetRxBytes != 3000 || first[0].NetTxBytes != 1500 {
		t.Fatalf(`首次累计计数异常: %+v`, first[0])
	}
	if first[0].NetRxRate != 0 || first[0].NetTxRate != 0 {
		t.Fatalf(`首次速率应为 0: %+v`, first[0])
	}
	second, err := s.ContainerStats([]string{`c-net`})
	if err != nil || len(second) != 1 {
		t.Fatalf(`第二次采样失败: rows=%v err=%v`, second, err)
	}
	if second[0].NetRxRate != 1000 || second[0].NetTxRate != 500 {
		t.Fatalf(`第二次速率 = rx %v tx %v，期望 1000/500`, second[0].NetRxRate, second[0].NetTxRate)
	}
}
