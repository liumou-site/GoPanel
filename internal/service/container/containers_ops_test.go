// containers_ops_test.go 容器列表与生命周期操作经伪引擎的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// listFixture 三条容器摘要：含端口映射、无端口、无名称。
func listFixture() []container.Summary {
	return []container.Summary{
		{
			ID:      `c11111111111`,
			Names:   []string{`/web-alpha`},
			Image:   `nginx:1.27`,
			State:   container.StateRunning,
			Status:  `Up 2 hours`,
			Created: 1700000000,
			Ports: []container.PortSummary{
				{PublicPort: 8080, PrivatePort: 80, Type: `tcp`},
				{PrivatePort: 53, Type: `udp`},
			},
		},
		{
			ID:      `c22222222222`,
			Names:   []string{`/db-Beta`},
			Image:   `postgres:16`,
			State:   container.StateExited,
			Status:  `Exited (0)`,
			Created: 1690000000,
		},
		{
			ID:      `c33333333333`,
			Image:   `busybox`,
			State:   container.StateCreated,
			Status:  `Created`,
			Created: 1680000000,
		},
	}
}

// TestListContainers 字段映射、名称过滤（大小写不敏感）与 status 参数透传。
func TestListContainers(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	s := &Service{}

	rows, err := s.ListContainers(``, true, ``)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ListContainers 不应报错: %v", err)
	}
	if rows == nil {
		t.Fatal("ListContainers 成功时不应返回 nil 数据")
	}
	if len(rows) != 3 {
		t.Fatalf("应返回 3 条容器，实际 %d", len(rows))
	}
	first := rows[0]
	if strings.Compare(first.ID, `c11111111111`) != 0 || strings.Compare(first.Name, `web-alpha`) != 0 || strings.Compare(first.Image, `nginx:1.27`) != 0 {
		t.Errorf("字段映射异常: %+v", first)
	}
	if strings.Compare(first.State, `running`) != 0 || strings.Compare(first.Status, `Up 2 hours`) != 0 || first.Created != 1700000000 {
		t.Errorf("状态/时间映射异常: %+v", first)
	}
	// 端口摘要：有宿主端口为 宿主:容器/协议，仅私有端口为 端口/协议
	want := []string{`8080:80/tcp`, `53/udp`}
	if len(first.Ports) != len(want) || strings.Compare(first.Ports[0], want[0]) != 0 || strings.Compare(first.Ports[1], want[1]) != 0 {
		t.Errorf("端口摘要 = %v，期望 %v", first.Ports, want)
	}
	// 无 Names 的容器名称为空
	if strings.Compare(rows[2].Name, ``) != 0 {
		t.Errorf("无名称容器的 Name 应为空，实际 %q", rows[2].Name)
	}

	// 名称过滤：大小写不敏感
	filtered, err := s.ListContainers(`ALPHA`, true, ``)
	if err != nil || filtered == nil {
		t.Fatalf("名称过滤不应报错: %v", err)
	}
	if len(filtered) != 1 || strings.Compare(filtered[0].Name, `web-alpha`) != 0 {
		t.Errorf("名称过滤结果异常: %+v", filtered)
	}

	// 无命中返回空列表（非 nil）且不报错
	empty, err := s.ListContainers(`no-such`, true, ``)
	if err != nil {
		t.Fatalf("无命中不应报错: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Errorf("无命中应返回空列表，实际 %+v", empty)
	}

	// status 过滤透传给引擎
	if _, err = s.ListContainers(``, true, `exited`); err != nil {
		t.Fatalf("status 过滤不应报错: %v", err)
	}
	if last := f.lastRequest(); !strings.Contains(last.RawQuery, `status`) {
		t.Errorf("status 过滤未透传到引擎，query = %q", last.RawQuery)
	}
}

// TestListContainersEngineError 引擎报错时错误透传、数据为 nil。
func TestListContainersEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `daemon exploded`})
	s := &Service{}

	rows, err := s.ListContainers(``, true, ``)
	if err == nil {
		t.Fatal("引擎报错时 ListContainers 应返回错误")
	}
	if rows != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", rows)
	}
}

// TestContainerAction 生命周期操作打到正确的引擎端点。
func TestContainerAction(t *testing.T) {
	cases := []struct {
		action     string
		wantMethod string
		wantPath   string
	}{
		{`start`, http.MethodPost, `/containers/c11111111111/start`},
		{`stop`, http.MethodPost, `/containers/c11111111111/stop`},
		{`restart`, http.MethodPost, `/containers/c11111111111/restart`},
		{`pause`, http.MethodPost, `/containers/c11111111111/pause`},
		{`unpause`, http.MethodPost, `/containers/c11111111111/unpause`},
		{`kill`, http.MethodPost, `/containers/c11111111111/kill`},
		{`remove`, http.MethodDelete, `/containers/c11111111111`},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			f := newFakeEngine(t)
			// 任一写端点命中都返回 204
			for _, p := range []string{
				`/containers/c11111111111/start`, `/containers/c11111111111/stop`,
				`/containers/c11111111111/restart`, `/containers/c11111111111/pause`,
				`/containers/c11111111111/unpause`, `/containers/c11111111111/kill`,
				`/containers/c11111111111`,
			} {
				f.handle(`POST`, p, func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusNoContent)
				})
				f.handle(`DELETE`, p, func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusNoContent)
				})
			}
			s := &Service{}
			stubCollect(s)

			if err := s.ContainerAction(`c11111111111`, tc.action); err != nil {
				t.Fatalf("ContainerAction(%s) 不应报错: %v", tc.action, err)
			}
			last := f.lastRequest()
			if strings.Compare(last.Method, tc.wantMethod) != 0 || strings.Compare(last.Path, tc.wantPath) != 0 {
				t.Errorf("请求 = %s %s，期望 %s %s", last.Method, last.Path, tc.wantMethod, tc.wantPath)
			}
		})
	}
}

// TestContainerActionInvalid 不支持的操作在发起引擎调用前被拒绝。
func TestContainerActionInvalid(t *testing.T) {
	f := newFakeEngine(t)
	s := &Service{}

	err := s.ContainerAction(`c11111111111`, `explode`)
	if err == nil {
		t.Fatal("非法 action 应返回错误")
	}
	if !strings.Contains(err.Error(), `不支持的操作`) {
		t.Errorf("错误应说明不支持的操作，实际 %v", err)
	}
	if got := f.recorded(); len(got) != 0 {
		t.Errorf("非法 action 不应发起引擎调用，实际 %v", got)
	}
}

// TestContainerActionEngineError 引擎拒绝（如容器不存在）时错误透传且不吞。
func TestContainerActionEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`DELETE`, `/containers/c11111111111`, http.StatusNotFound,
		map[string]string{`message`: `No such container: c11111111111`})
	s := &Service{}
	stubCollect(s)

	err := s.ContainerAction(`c11111111111`, `remove`)
	if err == nil {
		t.Fatal("引擎报错时 ContainerAction 应返回错误")
	}
	if !strings.Contains(err.Error(), `No such container`) {
		t.Errorf("错误应透传引擎原因，实际 %v", err)
	}
}

// TestPortSummary 端口摘要渲染（独立小函数补边界）。
func TestPortSummary(t *testing.T) {
	got := portSummary([]container.PortSummary{
		{PublicPort: 8080, PrivatePort: 80, Type: `tcp`},
		{PrivatePort: 53, Type: `udp`},
	})
	want := []string{`8080:80/tcp`, `53/udp`}
	if len(got) != len(want) {
		t.Fatalf("portSummary = %v，期望 %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Errorf("portSummary[%d] = %q，期望 %q", i, got[i], want[i])
		}
	}
	if empty := portSummary(nil); empty == nil || len(empty) != 0 {
		t.Errorf("无端口应返回空列表，实际 %+v", empty)
	}
}
