// runtime_client_test.go 统一端点解析的单测（不连真实引擎）。
package docker

import (
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"
)

// TestResolveEndpointEnvPriority DOCKER_HOST 优先于 KV / 配置默认值，
// 且按 socket 路径自动判定 Kiri 类型。
func TestResolveEndpointEnvPriority(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, settingsdata.DefaultKiriEndpoint)
	endpoint, kind, err := ResolveEndpoint()
	if err != nil {
		t.Fatalf("ResolveEndpoint 不应报错: %v", err)
	}
	if endpoint != settingsdata.DefaultKiriEndpoint || kind != settingsdata.KindKiri {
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
