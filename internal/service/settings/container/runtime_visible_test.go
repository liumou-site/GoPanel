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
		VisibleEngines: visible,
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

// TestRuntimeSaveVisibleOverwrites 每次保存以本次提交为准，不区分未提交与空数组。
func TestRuntimeSaveVisibleOverwrites(t *testing.T) {
	newSettingsTestEnv(t)

	visible := []string{settingsdata.KindKiri}
	if _, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, VisibleEngines: visible,
	}); err != nil {
		t.Fatalf("首次保存失败: %v", err)
	}

	// 本次未提交可见引擎：按空数组处理，恢复为展示全部。
	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, Kind: settingsdata.KindDocker,
	})
	if err != nil {
		t.Fatalf("二次保存失败: %v", err)
	}
	if len(cfg.VisibleEngines) != 0 {
		t.Errorf("未提交 visible_engines 应按展示全部处理: %+v", cfg.VisibleEngines)
	}

	// 再次显式提交范围。
	cfg, err = RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, VisibleEngines: visible,
	})
	if err != nil {
		t.Fatalf("清空可见引擎失败: %v", err)
	}
	if len(cfg.VisibleEngines) != 1 || strings.Compare(cfg.VisibleEngines[0], settingsdata.KindKiri) != 0 {
		t.Errorf("再次提交后应覆盖为本次范围，实际 %+v", cfg.VisibleEngines)
	}
}
