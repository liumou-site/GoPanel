// runtime_visible_test.go 列表默认展示引擎范围的持久化与归一化。
package container

import (
	"reflect"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestRuntimeVisibleEnginesSaveLoad 可见引擎只接受受支持类型，去重且按固定顺序保存。
func TestRuntimeVisibleEnginesSaveLoad(t *testing.T) {
	newSettingsTestEnv(t)

	visible := []string{`podman`, `KIRI`, `bogus`, `podman`}
	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint:       `tcp://127.0.0.1:2375`,
		Kind:           settingsdata.KindKiri,
		VisibleEngines: &visible,
	})
	if err != nil {
		t.Fatalf("RuntimeSave 不应报错: %v", err)
	}
	want := []string{settingsdata.KindKiri, settingsdata.KindPodman}
	if !reflect.DeepEqual(cfg.VisibleEngines, want) {
		t.Errorf("可见引擎归一化异常: %+v，期望 %+v", cfg.VisibleEngines, want)
	}

	ResetRuntimeCacheForTest()
	reloaded := RuntimeGet()
	if !reflect.DeepEqual(reloaded.VisibleEngines, want) {
		t.Errorf("KV 重载可见引擎异常: %+v", reloaded.VisibleEngines)
	}
}

// TestRuntimeSaveEmptyVisibleMeansAll 空数组表示展示全部；nil 表示不改动。
func TestRuntimeSaveEmptyVisibleMeansAll(t *testing.T) {
	newSettingsTestEnv(t)

	visible := []string{settingsdata.KindKiri}
	if _, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, VisibleEngines: &visible,
	}); err != nil {
		t.Fatalf("首次保存失败: %v", err)
	}

	// 未提交 visible_engines 的老客户端：保留原有范围。
	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, Kind: settingsdata.KindDocker,
	})
	if err != nil {
		t.Fatalf("二次保存失败: %v", err)
	}
	if len(cfg.VisibleEngines) != 1 || strings.Compare(cfg.VisibleEngines[0], settingsdata.KindKiri) != 0 {
		t.Errorf("未提交 visible_engines 时应保留原值: %+v", cfg.VisibleEngines)
	}

	// 显式空数组：恢复为展示全部。
	empty := []string{}
	cfg, err = RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, VisibleEngines: &empty,
	})
	if err != nil {
		t.Fatalf("清空可见引擎失败: %v", err)
	}
	if len(cfg.VisibleEngines) != 0 {
		t.Errorf("空数组应表示全部，实际 %+v", cfg.VisibleEngines)
	}
}
