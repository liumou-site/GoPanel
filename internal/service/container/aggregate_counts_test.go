package container

import (
	"net/http"
	"testing"

	"github.com/moby/moby/api/types/system"
)

// mountCountsInfo 挂载统计采集所需的 /info。
func mountCountsInfo(f *fakeEngine, containers, running, images int) {
	f.handleJSON(`GET`, `/info`, http.StatusOK, system.Info{
		Containers: containers, ContainersRunning: running, Images: images,
	})
}

// TestAggregateCountsSumsAllEngines 两个引擎的容器 / 运行中 / 镜像应相加。
func TestAggregateCountsSumsAllEngines(t *testing.T) {
	first := newFakeEngine(t)
	mountCountsInfo(first, 2, 1, 3)
	second := newFakeEngineNoLeakCheck(t)
	mountCountsInfo(second, 1, 0, 2)
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `liumou`},
	})()

	got, err := (&Service{}).AggregateCounts()
	if err != nil {
		t.Fatalf(`AggregateCounts: %v`, err)
	}
	if got.Engines != 2 || got.Available != 2 {
		t.Fatalf(`引擎计数异常: %+v`, got)
	}
	if got.Containers != 3 || got.ContainersRunning != 1 || got.Images != 5 {
		t.Fatalf(`资源合计异常: %+v`, got)
	}
}

// TestAggregateCountsSkipUnavailableEngine 不可达端点计入磁盘上的引擎总数，
// 但不贡献资源合计，Available 只统计采集成功的端点。
func TestAggregateCountsSkipUnavailableEngine(t *testing.T) {
	first := newFakeEngine(t)
	mountCountsInfo(first, 4, 2, 6)
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`},
		{Endpoint: `unix:///tmp/gopanel-not-exist.sock`, Kind: `podman`},
	})()

	got, err := (&Service{}).AggregateCounts()
	if err != nil {
		t.Fatalf(`AggregateCounts: %v`, err)
	}
	if got.Engines != 2 || got.Available != 1 {
		t.Fatalf(`引擎计数异常: %+v`, got)
	}
	if got.Containers != 4 || got.ContainersRunning != 2 || got.Images != 6 {
		t.Fatalf(`资源合计异常: %+v`, got)
	}
}
