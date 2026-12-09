// runtime_client_test.go 统一端点解析的单测（不连真实引擎）。
package container

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// TestResolveEndpointEnvPriority DOCKER_HOST 优先于 KV / 配置默认值，
// 且按 socket 路径自动判定 Kiri 类型。
func TestResolveEndpointEnvPriority(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultKiriEndpoint)
	endpoint, kind, err := ResolveEndpoint()
	if err != nil {
		t.Fatalf("ResolveEndpoint 不应报错: %v", err)
	}
	if strings.Compare(endpoint, settingsdata.DefaultKiriEndpoint) != 0 || strings.Compare(kind, settingsdata.KindKiri) != 0 {
		t.Fatalf("期望 %s / kiri，实际 %s / %s", settingsdata.DefaultKiriEndpoint, endpoint, kind)
	}
}

// TestResolveEndpointRejectsInvalidEnv 非法端点不静默回退，直接报错让配置问题可见。
func TestResolveEndpointRejectsInvalidEnv(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `ftp://127.0.0.1:2375`)
	if _, _, err := ResolveEndpoint(); err == nil {
		t.Fatal(`非法 DOCKER_HOST 应返回错误`)
	}
}

// TestResolveEndpointMultiEngineRequiresChoice 多引擎并存且未显式选择时，
// 不静默默认 Docker，报错并引导用户到设置页选择默认引擎。
func TestResolveEndpointMultiEngineRequiresChoice(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, ``)
	defer containersettings.SetEndpointExistsForTest(func(ep string) bool {
		return strings.Compare(ep, settingsdata.DefaultDockerEndpoint) == 0 || strings.Compare(ep, settingsdata.DefaultPodmanEndpoint) == 0
	})()
	// 非 root 运行时可连性会真实试连 socket，测试里替换为恒真
	defer containersettings.SetEndpointAccessibleForTest(func(string) bool { return true })()
	containersettings.ResetRuntimeCacheForTest()
	defer containersettings.ResetRuntimeCacheForTest()

	_, _, err := ResolveEndpoint()
	if err == nil {
		t.Fatal(`多引擎且未显式选择应报错`)
	}
	if !strings.Contains(err.Error(), `选择`) {
		t.Fatalf("错误应包含选择指引，实际: %v", err)
	}
}

// TestResolveEndpointSingleEngineAutoUse 仅检测到一个引擎时自动采用（含 Podman）。
func TestResolveEndpointSingleEngineAutoUse(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, ``)
	defer containersettings.SetEndpointExistsForTest(func(ep string) bool {
		return strings.Compare(ep, settingsdata.DefaultPodmanEndpoint) == 0
	})()
	// 非 root 运行时可连性会真实试连 socket，测试里替换为恒真
	defer containersettings.SetEndpointAccessibleForTest(func(string) bool { return true })()
	containersettings.ResetRuntimeCacheForTest()
	defer containersettings.ResetRuntimeCacheForTest()

	endpoint, kind, err := ResolveEndpoint()
	if err != nil {
		t.Fatalf("ResolveEndpoint 不应报错: %v", err)
	}
	if strings.Compare(endpoint, settingsdata.DefaultPodmanEndpoint) != 0 || strings.Compare(kind, settingsdata.KindPodman) != 0 {
		t.Fatalf("期望 %s / podman，实际 %s / %s", settingsdata.DefaultPodmanEndpoint, endpoint, kind)
	}
}
