// engine_detect_more_test.go 端点存在性检查与引擎候选组合判定的单测。
package container

import (
	"os"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestEndpointExists 端点存在性：unix 查文件，tcp 等远程端点视为存在。
func TestEndpointExists(t *testing.T) {
	dir := t.TempDir()
	sock := dir + `/exists.sock`
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatalf("写 socket 夹具失败: %v", err)
	}

	if !endpointExists(`unix://` + sock) {
		t.Error("存在的 unix socket 应判定为存在")
	}
	if endpointExists(`unix://` + dir + `/missing.sock`) {
		t.Error("缺失的 unix socket 应判定为不存在")
	}
	// 远程端点无法离线判定，视为存在（连通性交给 Probe）
	if !endpointExists(`tcp://127.0.0.1:2375`) {
		t.Error("tcp 端点应视为存在")
	}
	if endpointExists(`ht tp://bad-url`) {
		t.Error("非法 URL 应判定为不存在")
	}
}

// TestAvailableEnginesCombos 引擎候选组合：0/1/2 个本机引擎、自定义端点补入与去重。
func TestAvailableEnginesCombos(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, ``)
	ResetRuntimeCacheForTest()
	t.Cleanup(ResetRuntimeCacheForTest)
	// 非 root 运行时可连性会真实试连 socket，测试里替换为恒真
	defer SetEndpointAccessibleForTest(func(string) bool { return true })()

	dockerEP := settingsdata.DefaultDockerEndpoint
	kiriEP := settingsdata.DefaultKiriEndpoint

	t.Run(`无引擎`, func(t *testing.T) {
		defer SetEndpointExistsForTest(func(string) bool { return false })()
		if got := AvailableEngines(``); len(got) != 0 {
			t.Errorf("无引擎时应为空，实际 %+v", got)
		}
	})

	t.Run(`单引擎自动采用`, func(t *testing.T) {
		defer SetEndpointExistsForTest(func(ep string) bool { return strings.Compare(ep, dockerEP) == 0 })()
		got := AvailableEngines(``)
		if len(got) != 1 || strings.Compare(got[0].Kind, settingsdata.KindDocker) != 0 {
			t.Errorf("单引擎候选 = %+v", got)
		}
		if RequiresEngineChoice() {
			t.Error("单引擎不需要显式选择")
		}
	})

	t.Run(`多引擎需显式选择`, func(t *testing.T) {
		defer SetEndpointExistsForTest(func(ep string) bool { return strings.Compare(ep, dockerEP) == 0 || strings.Compare(ep, kiriEP) == 0 })()
		got := AvailableEngines(``)
		if len(got) != 2 {
			t.Errorf("多引擎候选 = %+v", got)
		}
		if !RequiresEngineChoice() {
			t.Error("多引擎且未显式选择时应要求显式选择")
		}
		// 显式选择（或 DOCKER_HOST）后不再要求
		t.Setenv(`DOCKER_HOST`, dockerEP)
		if RequiresEngineChoice() {
			t.Error("DOCKER_HOST 显式指定后不应再要求选择")
		}
		t.Setenv(`DOCKER_HOST`, ``)
	})

	t.Run(`自定义端点补入与去重`, func(t *testing.T) {
		defer SetEndpointExistsForTest(func(string) bool { return true })()
		// 自定义 unix 端点（非目录内默认端点）应补入并按路径推断类型
		got := AvailableEngines(`unix:///opt/my-podman/docker.sock`)
		found := false
		for _, c := range got {
			if strings.Compare(c.Endpoint, `unix:///opt/my-podman/docker.sock`) == 0 {
				found = true
				if strings.Compare(c.Kind, settingsdata.KindPodman) != 0 {
					t.Errorf("自定义端点类型 = %q，期望 %q", c.Kind, settingsdata.KindPodman)
				}
			}
		}
		if !found {
			t.Errorf("自定义端点应补入候选，实际 %+v", got)
		}
		// 配置端点与目录内默认端点重复时不重复出现
		got = AvailableEngines(dockerEP)
		seen := 0
		for _, c := range got {
			if strings.Compare(c.Endpoint, dockerEP) == 0 {
				seen++
			}
		}
		if seen != 1 {
			t.Errorf("重复端点应去重，实际出现 %d 次: %+v", seen, got)
		}
	})
}
