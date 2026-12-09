package proxyserver

// detect_container_test.go 容器形态探测与合并语义测试。
// 容器列表经 servicemgr.Svc.SetListFn 注入，不触达真实 Docker 守护进程。

import (
	"strings"
	"testing"

	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// stubContainers 注入容器列表（测试结束恢复默认实现）。
func stubContainers(t *testing.T, items []container.Summary) {
	t.Helper()
	servicemgr.Svc.SetListFn(func() []container.Summary { return items })
	t.Cleanup(func() { servicemgr.Svc.SetListFn(nil) })
}

func TestContainerStatuses(t *testing.T) {
	stubContainers(t, []container.Summary{
		{ID: `aaa`, Names: []string{`/openresty`}, Image: `openresty/openresty:1.31.1.1-2-noble`,
			State: `running`, Status: `Up 2 hours`},
		{ID: `bbb`, Names: []string{`/caddy-stopped`}, Image: `caddy:2.8`,
			State: `exited`, Status: `Exited (0)`},
		{ID: `ccc`, Names: []string{`/redis`}, Image: `redis:7`, State: `running`},
	})

	got := containerStatuses()
	resty, ok := got[`openresty`]
	if !ok || !resty.Installed || !resty.Running {
		t.Fatalf("运行中的 openresty 容器应命中并判定运行中: %+v", resty)
	}
	if strings.Compare(resty.RunMode, servicemgrdata.ModeDocker) != 0 || resty.Container == nil ||
		strings.Compare(resty.Container.Name, `openresty`) != 0 {
		t.Fatalf("容器形态字段不符: %+v", resty)
	}
	caddy, ok := got[`caddy`]
	if !ok || !caddy.Installed || caddy.Running {
		t.Fatalf("已停止的 caddy 容器应视为已安装未运行: %+v", caddy)
	}
	if _, ok := got[`nginx`]; ok {
		t.Fatal("无 nginx 镜像容器时不应命中 nginx")
	}
}

func TestContainerStatusesEmptyInput(t *testing.T) {
	stubContainers(t, []container.Summary{{ID: `x`, Image: `nginx:1.25`, State: `running`}})
	if got := servicemgr.Svc.ContainerStatuses(nil); len(got) != 0 {
		t.Fatalf("空名单应返回空结果: %v", got)
	}
}

func TestMergeContainerStatus(t *testing.T) {
	dockerRunning := map[string]*servicemgrdata.Status{
		`openresty`: {
			Installed: true, Running: true, RunMode: servicemgrdata.ModeDocker,
			Container: &servicemgrdata.ContainerInfo{Name: `openresty`, Image: `openresty/openresty:1.31`},
		},
	}
	dockerStopped := map[string]*servicemgrdata.Status{
		`openresty`: {
			Installed: true, Running: false, RunMode: servicemgrdata.ModeDocker,
			Container: &servicemgrdata.ContainerInfo{Name: `openresty`, Image: `openresty/openresty:1.31`},
		},
	}

	cases := []struct {
		name       string
		native     proxyserverdata.ServerStatus
		containers map[string]*servicemgrdata.Status
		want       proxyserverdata.ServerStatus
	}{
		{
			name:       "仅容器运行中（宿主机无任何痕迹）",
			native:     proxyserverdata.ServerStatus{},
			containers: dockerRunning,
			want: proxyserverdata.ServerStatus{Installed: true, Running: true,
				RunMode: servicemgrdata.ModeDocker, Container: `openresty`, Image: `openresty/openresty:1.31`},
		},
		{
			name:       "仅容器已停止",
			native:     proxyserverdata.ServerStatus{},
			containers: dockerStopped,
			want: proxyserverdata.ServerStatus{Installed: true, Running: false,
				RunMode: servicemgrdata.ModeDocker, Container: `openresty`, Image: `openresty/openresty:1.31`},
		},
		{
			name:       "原生已安装未运行 + 容器运行中",
			native:     proxyserverdata.ServerStatus{Installed: true},
			containers: dockerRunning,
			want: proxyserverdata.ServerStatus{Installed: true, Running: true,
				RunMode: servicemgrdata.ModeDocker, Container: `openresty`, Image: `openresty/openresty:1.31`},
		},
		{
			name:       "仅原生运行中（无容器）",
			native:     proxyserverdata.ServerStatus{Installed: true, Running: true},
			containers: map[string]*servicemgrdata.Status{},
			want:       proxyserverdata.ServerStatus{Installed: true, Running: true, RunMode: servicemgrdata.ModeNative},
		},
		{
			name:       "仅原生已安装未运行（无容器）",
			native:     proxyserverdata.ServerStatus{Installed: true},
			containers: nil,
			want:       proxyserverdata.ServerStatus{Installed: true, RunMode: servicemgrdata.ModeNative},
		},
		{
			name:       "都未安装",
			native:     proxyserverdata.ServerStatus{},
			containers: nil,
			want:       proxyserverdata.ServerStatus{},
		},
	}
	for _, tc := range cases {
		got := mergeContainerStatus(`openresty`, tc.native, tc.containers)
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
