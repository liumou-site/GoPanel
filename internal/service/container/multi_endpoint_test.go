// multi_endpoint_test.go 多引擎容器聚合与归属路由的单测。
package container

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/moby/moby/api/types/container"
)

// TestNewRuntimeTargetUsesSocketKind 已知默认 socket 的引擎类型以地址为准，
// 上层设置里的 kind 写错也不能让 Docker 容器被标成 LXC。
func TestNewRuntimeTargetUsesSocketKind(t *testing.T) {
	target := newRuntimeTarget(settingsdata.DefaultDockerEndpoint, settingsdata.KindLXC)
	if strings.Compare(target.Kind, settingsdata.KindDocker) != 0 {
		t.Errorf(`Docker socket 应归属 docker，实际 %+v`, target)
	}
}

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
		if strings.Compare(rows[i].Engine, `docker`) != 0 || strings.Compare(rows[i].Owner, `root`) != 0 {
			t.Errorf("默认引擎条目归属异常: %+v", rows[i])
		}
	}
	last := rows[3]
	if strings.Compare(last.ID, `c99999999999`) != 0 || strings.Compare(last.Engine, `podman`) != 0 || strings.Compare(last.Owner, `testuser`) != 0 {
		t.Errorf("用户引擎条目归属异常: %+v", last)
	}

	// 名称过滤跨引擎生效
	filtered, err := (&Service{}).ListContainers(`podman`, true, ``)
	if err != nil || len(filtered) != 1 || strings.Compare(filtered[0].ID, `c99999999999`) != 0 {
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
	// ContainerAction 会触发写操作后的异步概览刷新（InvalidateInfo）；注入即时
	// 完成的采集替身，避免刷新 goroutine 在清理阶段拖尾 —— 此时 t.Setenv 已还原
	// DOCKER_HOST，goroutine 重新解析端点可能连到宿主机真实引擎（goleak 误报，
	// 且高负载下会连环拖垮后续测试的检查）。
	stubCollect(svc)
	if _, err := svc.ListContainers(``, true, ``); err != nil {
		t.Fatalf("准备列表失败: %v", err)
	}
	if err := svc.ContainerAction(`c99999999999`, `start`); err != nil {
		t.Fatalf("启停操作应路由到容器所属引擎: %v", err)
	}
	if last := second.lastRequest(); strings.Compare(last.Path, `/containers/c99999999999/start`) != 0 {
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
	if len(rows) != 1 || strings.Compare(rows[0].Engine, `podman`) != 0 || strings.Compare(rows[0].Owner, `alice`) != 0 {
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
	if strings.Compare(detail.ID, `c99999999999`) != 0 {
		t.Errorf("详情返回了错误容器: %+v", detail)
	}
	if _, err := svc.ContainerStats([]string{`c99999999999`}); err != nil {
		t.Fatalf("资源采样不应报错: %v", err)
	}
	if last := second.lastRequest(); strings.Compare(last.Path, `/containers/c99999999999/stats`) != 0 {
		t.Errorf("资源采样未落到用户引擎，last=%+v", last)
	}
}

// TestClientForRefRejectsAmbiguousName 两个引擎都有同名容器时必须拒绝，
// 不能静默命中第一个；否则启停 / 删除可能作用到另一个用户的引擎。
func TestClientForRefRejectsAmbiguousName(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/containers/shared/json`, http.StatusOK, map[string]string{`Id`: `first`})
	second := newFakeEngineNoLeakCheck(t)
	second.handleJSON(`GET`, `/containers/shared/json`, http.StatusOK, map[string]string{`Id`: `second`})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `testuser`},
	})()

	cli, err := (&Service{}).clientForRef(`shared`)
	if cli != nil {
		_ = cli.Close()
		t.Fatal(`歧义名称不应返回可用的客户端`)
	}
	if err == nil || !strings.Contains(err.Error(), `多个引擎存在同名容器`) {
		t.Fatalf(`歧义名称应明确拒绝，实际 %v`, err)
	}
}

// TestListContainersResultDegraded 部分引擎不可达时列表照常返回可用引擎的
// 容器，失败端点进 degraded 显式告知 —— 多用户 rootless 引擎随会话起停，
// 「列表静默缺一块」最误导排查（GUI 上渲染为「部分容器引擎本轮不可达」黄条）。
func TestListContainersResultDegraded(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())

	dead := `unix:///tmp/gopanel-e2e-missing-engine.sock`
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: dead, Kind: `podman`, Owner: `testuser`},
	})()

	result, err := (&Service{}).ListContainersResult(``, true, ``)
	if err != nil {
		t.Fatalf("部分引擎不可达不应整体失败: %v", err)
	}
	if len(result.Items) != 3 {
		t.Fatalf("可达引擎容器应照常返回，实际 %d 条（%+v）", len(result.Items), result.Items)
	}
	if len(result.Degraded) != 1 {
		t.Fatalf("degraded 应恰有 1 条，实际 %d（%+v）", len(result.Degraded), result.Degraded)
	}
	d := result.Degraded[0]
	if strings.Compare(d.Endpoint, dead) != 0 || strings.Compare(d.Kind, `podman`) != 0 || strings.Compare(d.Owner, `testuser`) != 0 || strings.Compare(d.Reason, ``) == 0 {
		t.Errorf("degraded 端点信息不完整: %+v", d)
	}
}

// TestListContainersExplicitEngineSkipsOthers 显式筛选 Kiri 时只探测 Kiri；
// 其他引擎本轮是否可达不应出现在 degraded 里（前端不再弹无关告警）。
func TestListContainersExplicitEngineSkipsOthers(t *testing.T) {
	kiri := newFakeEngine(t)
	kiri.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	brokenDocker := newFakeEngineNoLeakCheck(t)
	brokenDocker.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `docker down`})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + brokenDocker.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + kiri.sock, Kind: `kiri`, Owner: `root`},
	})()

	result, err := (&Service{}).ListContainersResultFiltered(``, true, ``, `kiri`)
	if err != nil {
		t.Fatalf("指定引擎查询不应整体失败: %v", err)
	}
	if len(result.Items) != 3 {
		t.Fatalf("应只返回 Kiri 的 3 条容器，实际 %d（%+v）", len(result.Items), result.Items)
	}
	if len(result.Degraded) != 0 {
		t.Fatalf("指定引擎后不应出现其他引擎告警: %+v", result.Degraded)
	}
	if last := brokenDocker.lastRequest(); strings.Compare(last.Path, ``) != 0 {
		t.Errorf("指定 Kiri 时不应探测 Docker，实际请求 %+v", last)
	}
}

// TestListContainersAllEnginesDown 全部引擎不可达时才整体失败 ——
// 与「部分失败只降级」的边界保持一致。
func TestListContainersAllEnginesDown(t *testing.T) {
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix:///tmp/gopanel-e2e-missing-a.sock`, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix:///tmp/gopanel-e2e-missing-b.sock`, Kind: `podman`, Owner: `testuser`},
	})()

	result, err := (&Service{}).ListContainersResult(``, true, ``)
	if err == nil {
		t.Fatalf("全部引擎不可达时应返回错误，实际 %+v", result)
	}
	if result != nil && len(result.Items) > 0 {
		t.Errorf("整体失败时不应返回容器数据: %+v", result)
	}
}

// TestContainerListResultJSONShape 响应契约：items 必有；degraded 为空时省略
// （omitempty），非空时端点四字段齐全 —— 前端 DockerContainerListResult
// 与「部分引擎本轮不可达」提示条依赖这两个键。
func TestContainerListResultJSONShape(t *testing.T) {
	data, err := json.Marshal(ContainerListResult{Items: []ContainerItem{{ID: `a`}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"items"`) {
		t.Fatalf("items 键缺失: %s", data)
	}
	if strings.Contains(string(data), `"degraded"`) {
		t.Fatalf("无降级时 degraded 应省略: %s", data)
	}

	data, err = json.Marshal(ContainerListResult{
		Items:    []ContainerItem{{ID: `a`}},
		Degraded: []DegradedTarget{{Endpoint: `unix:///x.sock`, Kind: `podman`, Owner: `u1`, Reason: `down`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"items"`, `"degraded"`, `"endpoint"`, `"kind"`, `"owner"`, `"reason"`} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("degraded 非空时 %s 键缺失: %s", key, data)
		}
	}
}
