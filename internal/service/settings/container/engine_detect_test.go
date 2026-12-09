// engine_detect_test.go 本机引擎探测与「多引擎强制选择」判定的单测。
package container

import (
	"os"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestMain 把用户态引擎扫描固定到不存在的目录，避免宿主机真实
// /run/user、/home 下的 socket 影响引擎组合断言。
func TestMain(m *testing.M) {
	restore := SetUserEngineRootsForTest(`/nonexistent/gopanel-runuser`, `/nonexistent/gopanel-home`)
	code := m.Run()
	restore()
	os.Exit(code)
}

// fakeExists 按给定端点集合模拟存在性与可连性检查，返回还原函数。
// 非 root 运行时 endpointAccessible 会真实试连 socket，测试里一并替换为恒真，
// 避免宿主机用户身份影响引擎组合断言。
func fakeExists(existing ...string) func() {
	set := make(map[string]bool, len(existing))
	for _, ep := range existing {
		set[ep] = true
	}
	restoreExists := SetEndpointExistsForTest(func(ep string) bool { return set[ep] })
	restoreAccessible := SetEndpointAccessibleForTest(func(string) bool { return true })
	return func() {
		restoreAccessible()
		restoreExists()
	}
}

// resetRuntimeChoice 重置引擎设置缓存并注册还原。
func resetRuntimeChoice(t *testing.T) {
	t.Helper()
	ResetRuntimeCacheForTest()
	// 用户态引擎扫描指向空目录：测试结果不受宿主机真实 /run/user、/home 影响
	t.Cleanup(SetUserEngineRootsForTest(t.TempDir(), t.TempDir()))
	t.Cleanup(ResetRuntimeCacheForTest)
}

// TestAvailableEnginesSingle 仅一个引擎存在：自动采用，不需要选择。
func TestAvailableEnginesSingle(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, ``)
	defer fakeExists(settingsdata.DefaultPodmanEndpoint)()
	resetRuntimeChoice(t)

	cands := AvailableEngines(settingsdata.DefaultDockerEndpoint)
	if len(cands) != 1 || strings.Compare(cands[0].Kind, settingsdata.KindPodman) != 0 {
		t.Fatalf("期望仅 Podman 候选，实际 %+v", cands)
	}
	if RequiresEngineChoice() {
		t.Fatal(`单引擎不应要求显式选择`)
	}
}

// TestRequiresEngineChoiceMulti 多引擎并存且未显式选择：必须显式选择。
func TestRequiresEngineChoiceMulti(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, ``)
	defer fakeExists(settingsdata.DefaultDockerEndpoint, settingsdata.DefaultPodmanEndpoint)()
	resetRuntimeChoice(t)

	if !RequiresEngineChoice() {
		t.Fatal(`多引擎且未显式选择应要求用户选择`)
	}
	if got := DetectEngines(); len(got) != 5 || !got[0].Exists || strings.Compare(got[2].Kind, settingsdata.KindPodman) != 0 {
		t.Fatalf("引擎列表应含 5 个已知候选且 docker/podman 存在，实际 %+v", got)
	}
}

// TestRequiresEngineChoiceResolved 显式来源（DOCKER_HOST / KV 保存）不再要求选择。
func TestRequiresEngineChoiceResolved(t *testing.T) {
	defer fakeExists(settingsdata.DefaultDockerEndpoint, settingsdata.DefaultPodmanEndpoint)()
	resetRuntimeChoice(t)

	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultDockerEndpoint)
	if RequiresEngineChoice() {
		t.Fatal(`DOCKER_HOST 显式指定后不应要求选择`)
	}

	t.Setenv(`DOCKER_HOST`, ``)
	runtimeMu.Lock()
	runtimeCache = &settingsdata.RuntimeSettings{
		Endpoint: settingsdata.DefaultDockerEndpoint, Kind: settingsdata.KindDocker, UserSelected: true,
	}
	runtimeLoaded = true
	runtimeMu.Unlock()
	if RequiresEngineChoice() {
		t.Fatal(`KV 已保存选择后不应要求选择`)
	}
}

// TestAvailableEnginesCustomEndpoint 配置的自定义端点存在时补入候选并去重。
func TestAvailableEnginesCustomEndpoint(t *testing.T) {
	defer fakeExists(settingsdata.DefaultDockerEndpoint, `unix:///run/custom.sock`)()
	cands := AvailableEngines(`unix:///run/custom.sock`)
	if len(cands) != 2 {
		t.Fatalf("期望 docker + 自定义 2 个候选，实际 %+v", cands)
	}
	if strings.Compare(cands[1].Endpoint, `unix:///run/custom.sock`) != 0 || strings.Compare(cands[1].Kind, settingsdata.KindDocker) != 0 {
		t.Fatalf("自定义端点候选异常: %+v", cands[1])
	}
	if again := AvailableEngines(settingsdata.DefaultDockerEndpoint); len(again) != 1 {
		t.Fatalf("configured 端点与已知端点重复时应去重，实际 %+v", again)
	}
}
