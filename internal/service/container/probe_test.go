// probe_test.go Probe 引擎探测边界（引擎识别 / 非法端点 / 不可达）的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/moby/moby/api/types/system"
)

// mountEngineInfo 挂载 /version 与 /info（Probe 的引擎识别依据）。
func mountEngineInfo(f *fakeEngine, ver system.VersionResponse, info system.Info) {
	f.handleJSON(`GET`, `/version`, http.StatusOK, ver)
	f.handleJSON(`GET`, `/info`, http.StatusOK, info)
}

// TestProbeKinds 按版本组件与 Info 识别 Docker / Podman / Kiri。
func TestProbeKinds(t *testing.T) {
	cases := []struct {
		name     string
		ver      system.VersionResponse
		info     system.Info
		wantKind string
	}{
		{
			// 注意：子测试名会进 t.TempDir() 路径，而 DetectRuntimeKind 按路径
			// 子串推断引擎，因此子测试名不能出现 kiri / podman 字样。
			name:     `默认引擎`,
			ver:      system.VersionResponse{Version: `27.5.1`, APIVersion: fakeAPIVersion},
			info:     system.Info{Name: `dev-host`, OperatingSystem: `Ubuntu 24.04`},
			wantKind: settingsdata.KindDocker,
		},
		{
			name: `版本组件识别`,
			ver: system.VersionResponse{Version: `4.9.3`, APIVersion: fakeAPIVersion,
				Components: []system.ComponentVersion{{Name: `Podman Engine`, Version: `4.9.3`}}},
			wantKind: settingsdata.KindPodman,
		},
		{
			name:     `Info 名称识别`,
			ver:      system.VersionResponse{Version: `1.0`, APIVersion: fakeAPIVersion},
			info:     system.Info{Name: `kiri`},
			wantKind: settingsdata.KindKiri,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeEngine(t)
			mountEngineInfo(f, tc.ver, tc.info)

			out := Probe(``)
			// 错误与数据双 nil 都要查：Reachable 为真时 Message 应为空
			if !out.Reachable {
				t.Fatalf("探测应成功，实际 %+v", out)
			}
			if strings.Compare(out.Message, ``) != 0 {
				t.Errorf("探测成功时不应有 Message，实际 %q", out.Message)
			}
			if strings.Compare(out.Kind, tc.wantKind) != 0 {
				t.Errorf("Kind = %q，期望 %q", out.Kind, tc.wantKind)
			}
			if strings.Compare(out.Version, tc.ver.Version) != 0 || strings.Compare(out.APIVersion, tc.ver.APIVersion) != 0 {
				t.Errorf("版本信息 = %s/%s，期望 %s/%s",
					out.Version, out.APIVersion, tc.ver.Version, tc.ver.APIVersion)
			}
			if strings.Compare(out.Endpoint, `unix://`+f.sock) != 0 {
				t.Errorf("Endpoint = %q，期望 unix://%s", out.Endpoint, f.sock)
			}
		})
	}
}

// TestProbeInvalidEndpoint 非法端点以 Reachable=false + Message 表达（不 panic）。
func TestProbeInvalidEndpoint(t *testing.T) {
	out := Probe(`ftp://127.0.0.1:2375`)
	if out.Reachable {
		t.Fatal("非法端点不应可达")
	}
	if strings.Compare(out.Message, ``) == 0 {
		t.Error("非法端点应给出原因")
	}
}

// TestProbeUnreachable 引擎不可达时以 Reachable=false + Message 表达。
func TestProbeUnreachable(t *testing.T) {
	out := Probe(`unix:///nonexistent/gopanel-test/docker.sock`)
	if out.Reachable {
		t.Fatal("不存在的 socket 不应可达")
	}
	if !strings.Contains(out.Message, `无法连接引擎`) {
		t.Errorf("Message 应说明连接失败，实际 %q", out.Message)
	}
	if strings.Compare(out.Endpoint, `unix:///nonexistent/gopanel-test/docker.sock`) != 0 {
		t.Errorf("Endpoint 应原样返回，实际 %q", out.Endpoint)
	}
}

// TestProbeEmptyEndpoint 空端点走 ResolveEndpoint（DOCKER_HOST 优先）。
func TestProbeEmptyEndpoint(t *testing.T) {
	f := newFakeEngine(t)
	mountEngineInfo(f, system.VersionResponse{Version: `27.5.1`, APIVersion: fakeAPIVersion},
		system.Info{Name: `dev-host`})

	out := Probe(``)
	if !out.Reachable {
		t.Fatalf("空端点应走 DOCKER_HOST 解析并探测成功，实际 %+v", out)
	}
	if strings.Compare(out.Endpoint, `unix://`+f.sock) != 0 {
		t.Errorf("Endpoint = %q，期望 unix://%s", out.Endpoint, f.sock)
	}
}
