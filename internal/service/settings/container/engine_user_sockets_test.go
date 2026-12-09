// engine_user_sockets_test.go 用户级引擎端点扫描与归属解析的单测。
package container

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// listenUnixSocket 创建真实 unix socket 文件（仅用于判定 ModeSocket），返回路径。
func listenUnixSocket(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	lis, err := net.Listen(`unix`, path)
	if err != nil {
		t.Fatalf("监听 unix socket 失败: %v", err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	t.Cleanup(func() { _ = os.Remove(path) })
}

// TestUserEngineCandidatesScan 扫描 /run/user 与 /home 下的用户引擎 socket。
func TestUserEngineCandidatesScan(t *testing.T) {
	runRoot, homeRoot := t.TempDir(), t.TempDir()
	defer SetUserEngineRootsForTest(runRoot, homeRoot)()

	// rootless Podman：uid 目录 + podman/podman.sock
	podmanSock := filepath.Join(runRoot, `999999`, `podman`, `podman.sock`)
	listenUnixSocket(t, podmanSock)
	// 用户态 Kiri：~/.kiri/run/docker.sock
	kiriSock := filepath.Join(homeRoot, `alice`, `.kiri`, `run`, `docker.sock`)
	listenUnixSocket(t, kiriSock)
	// root 的 uid 目录应跳过（默认端点已覆盖）
	listenUnixSocket(t, filepath.Join(runRoot, `0`, `podman`, `podman.sock`))
	// 普通文件不是 socket，不应入列
	notSock := filepath.Join(runRoot, `888888`, `podman`, `podman.sock`)
	if err := os.MkdirAll(filepath.Dir(notSock), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(notSock, nil, 0o600); err != nil {
		t.Fatalf("写普通文件失败: %v", err)
	}

	got := UserEngineCandidates()
	if len(got) != 2 {
		t.Fatalf("应扫描到 2 个用户引擎，实际 %+v", got)
	}
	byKind := map[string]settingsdata.EngineCandidate{}
	for _, c := range got {
		byKind[c.Kind] = c
	}
	kiri := byKind[settingsdata.KindKiri]
	if strings.Compare(kiri.Endpoint, `unix://`+kiriSock) != 0 || strings.Compare(kiri.Owner, `alice`) != 0 || strings.Compare(kiri.Label, `Kiri（alice）`) != 0 {
		t.Errorf("用户态 Kiri 候选异常: %+v", kiri)
	}
	if strings.Compare(runtime.GOOS, `linux`) == 0 && strings.Compare(kiri.RestrictedReason, ``) == 0 {
		t.Errorf("Linux 用户态 Kiri 应标记受限: %+v", kiri)
	}
	podman := byKind[settingsdata.KindPodman]
	if strings.Compare(podman.Endpoint, `unix://`+podmanSock) != 0 || strings.Compare(podman.Owner, `999999`) != 0 ||
		!strings.HasPrefix(podman.Label, `Podman（`) {
		t.Errorf("rootless Podman 候选异常: %+v", podman)
	}
	// 可用引擎列表必须剔除受限端点：Linux 上用户态 Kiri 不能跑容器。
	// 不断言总数（宿主机可能真实装有 Docker/Kiri/Podman），只断言端点取舍。
	avail := AvailableEngines(``)
	foundPodman := false
	for _, c := range avail {
		if strings.Compare(c.Endpoint, `unix://`+kiriSock) == 0 && strings.Compare(runtime.GOOS, `linux`) == 0 {
			t.Fatalf("受限的用户态 Kiri 不应进入可用引擎列表: %+v", c)
		}
		if strings.Compare(c.Endpoint, `unix://`+podmanSock) == 0 {
			foundPodman = true
		}
	}
	if !foundPodman {
		t.Fatalf("rootless Podman 应进入可用引擎列表: %+v", avail)
	}
}

// TestOwnerOfEndpoint 端点归属：/run/user 按 uid、/home 取用户名、系统 socket 归 root。
func TestOwnerOfEndpoint(t *testing.T) {
	cases := []struct{ endpoint, want string }{
		{`unix:///run/user/999999/podman/podman.sock`, `999999`},
		{`unix:///home/alice/.kiri/run/docker.sock`, `alice`},
		{`unix:///run/podman/podman.sock`, `root`},
		{`unix:///root/.kiri/run/docker.sock`, `root`},
		{`tcp://127.0.0.1:2375`, ``},
	}
	for _, c := range cases {
		if got := OwnerOfEndpoint(c.endpoint); strings.Compare(got, c.want) != 0 {
			t.Errorf("OwnerOfEndpoint(%q) = %q，期望 %q", c.endpoint, got, c.want)
		}
	}
}

// TestCandidateLabel 展示名：系统级不带用户，用户级带所属用户。
func TestCandidateLabel(t *testing.T) {
	if got := CandidateLabel(settingsdata.KindPodman, ``); strings.Compare(got, `Podman`) != 0 {
		t.Errorf("空归属展示名 = %q", got)
	}
	if got := CandidateLabel(settingsdata.KindKiri, `root`); strings.Compare(got, `Kiri`) != 0 {
		t.Errorf("root 归属不应加后缀: %q", got)
	}
	if got := CandidateLabel(settingsdata.KindPodman, `alice`); strings.Compare(got, `Podman（alice）`) != 0 {
		t.Errorf("用户归属展示名 = %q", got)
	}
}
