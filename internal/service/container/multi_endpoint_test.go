// multi_endpoint_test.go 多引擎容器聚合与归属路由的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// twoFixture 第二引擎的容器列表：ID 与 listFixture 不重叠。
func twoFixture() []container.Summary {
	return []container.Summary{
		{
			ID:      `c99999999999`,
			Names:   []string{`/user-podman`},
			Image:   `busybox:latest`,
			State:   container.StateRunning,
			Status:  `Up 3 minutes`,
			Created: 1710000000,
		},
	}
}

// TestListContainersAggregated 多引擎列表合并并标注引擎 / 所属用户。
func TestListContainersAggregated(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	second := newFakeEngineNoLeakCheck(t)
	second.handleJSON(`GET`, `/containers/json`, http.StatusOK, twoFixture())

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `testuser`},
	})()

	rows, err := (&Service{}).ListContainers(``, true, ``)
	if err != nil {
		t.Fatalf("聚合列表不应报错: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("应合并 3+1 条容器，实际 %d（%+v）", len(rows), rows)
	}
	for i := 0; i < 3; i++ {
		if rows[i].Engine != `docker` || rows[i].Owner != `root` {
			t.Errorf("默认引擎条目归属异常: %+v", rows[i])
		}
	}
	last := rows[3]
	if last.ID != `c99999999999` || last.Engine != `podman` || last.Owner != `testuser` {
		t.Errorf("用户引擎条目归属异常: %+v", last)
	}

	// 名称过滤跨引擎生效
	filtered, err := (&Service{}).ListContainers(`podman`, true, ``)
	if err != nil || len(filtered) != 1 || filtered[0].ID != `c99999999999` {
		t.Errorf("跨引擎名称过滤异常: %v %+v", err, filtered)
	}
}

// TestContainerActionRoutesToOwner 列表登记归属后，启停操作打到容器所属引擎。
func TestContainerActionRoutesToOwner(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	second := newFakeEngineNoLeakCheck(t)
	second.handleJSON(`GET`, `/containers/json`, http.StatusOK, twoFixture())
	second.handle(`POST`, `/containers/c99999999999/start`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `testuser`},
	})()

	svc := &Service{}
	if _, err := svc.ListContainers(``, true, ``); err != nil {
		t.Fatalf("准备列表失败: %v", err)
	}
	if err := svc.ContainerAction(`c99999999999`, `start`); err != nil {
		t.Fatalf("启停操作应路由到容器所属引擎: %v", err)
	}
	if last := second.lastRequest(); last.Path != `/containers/c99999999999/start` {
		t.Errorf("操作未落到用户引擎端点，last=%+v", last)
	}
	if last := first.lastRequest(); strings.Contains(last.Path, `start`) {
		t.Errorf("默认引擎不应收到其他引擎容器的操作: %+v", last)
	}
}

// TestListContainersAggregatedToleratesBrokenTarget 单个端点故障不影响其他引擎的列表。
func TestListContainersAggregatedToleratesBrokenTarget(t *testing.T) {
	good := newFakeEngine(t)
	good.handleJSON(`GET`, `/containers/json`, http.StatusOK, twoFixture())
	broken := newFakeEngineNoLeakCheck(t)
	broken.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `boom`})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + good.sock, Kind: `podman`, Owner: `alice`},
		{Endpoint: `unix://` + broken.sock, Kind: `docker`, Owner: `root`},
	})()

	rows, err := (&Service{}).ListContainers(``, true, ``)
	if err != nil {
		t.Fatalf("单端点故障不应让整个列表失败: %v", err)
	}
	if len(rows) != 1 || rows[0].Engine != `podman` || rows[0].Owner != `alice` {
		t.Errorf("应保留可用引擎的容器，实际 %+v", rows)
	}
}

// TestListContainersAllTargetsBroken 全部端点故障时返回错误（不再静默空列表）。
func TestListContainersAllTargetsBroken(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `boom`})
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + f.sock, Kind: `docker`, Owner: `root`},
	})()

	rows, err := (&Service{}).ListContainers(``, true, ``)
	if err == nil {
		t.Fatal("全部端点故障应返回错误")
	}
	if rows != nil {
		t.Errorf("出错时不应返回数据: %+v", rows)
	}
}

// TestContainerDetailAndStatsRouteToOwner 详情 / 资源采样同样按归属路由，
// 不会落到默认引擎上（否则会 404 或读到同名容器）。
func TestContainerDetailAndStatsRouteToOwner(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	second := newFakeEngineNoLeakCheck(t)
	second.handleJSON(`GET`, `/containers/json`, http.StatusOK, twoFixture())
	second.handleJSON(`GET`, `/containers/c99999999999/json`, http.StatusOK, map[string]any{
		`Id`: `c99999999999`, `Name`: `/user-podman`, `State`: map[string]any{`Status`: `running`, `Running`: true},
	})
	second.handleJSON(`GET`, `/containers/c99999999999/stats`, http.StatusOK, map[string]any{})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `testuser`},
	})()

	svc := &Service{}
	if _, err := svc.ListContainers(``, true, ``); err != nil {
		t.Fatalf("准备列表失败: %v", err)
	}
	detail, err := svc.ContainerDetail(`c99999999999`)
	if err != nil {
		t.Fatalf("详情应路由到用户引擎: %v", err)
	}
	if detail.ID != `c99999999999` {
		t.Errorf("详情返回了错误容器: %+v", detail)
	}
	if _, err := svc.ContainerStats([]string{`c99999999999`}); err != nil {
		t.Fatalf("资源采样不应报错: %v", err)
	}
	if last := second.lastRequest(); last.Path != `/containers/c99999999999/stats` {
		t.Errorf("资源采样未落到用户引擎，last=%+v", last)
	}
}
