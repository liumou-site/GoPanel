// auto_test.go 自动体检的触发判据：启动时是否需要补采、什么算过期。
package systemcheck

import (
	"testing"
	"time"
)

func TestNeedAutoRefresh(t *testing.T) {
	useTempSnapshot(t)
	if !needAutoRefresh() {
		t.Fatal(`没有快照时应需要刷新`)
	}

	fresh := sampleSummary()
	fresh.CollectedAt = time.Now().Unix()
	saveSnapshot(fresh)
	if needAutoRefresh() {
		t.Fatal(`刚体检过不应立即刷新`)
	}

	stale := sampleSummary()
	stale.CollectedAt = time.Now().Add(-2 * autoRefreshInterval).Unix()
	saveSnapshot(stale)
	if !needAutoRefresh() {
		t.Fatal(`超过一个周期应需要刷新`)
	}

	stale.CollectedAt = 0
	saveSnapshot(stale)
	if !needAutoRefresh() {
		t.Fatal(`完成时间未知时应需要刷新`)
	}
}
