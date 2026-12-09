// runtime_save_test.go 容器引擎设置持久化（KV + 内存缓存）的单测。
package container

import (
	"path/filepath"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"cnb.cool/liumou178/GoPanel/internal/config"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newSettingsTestEnv 建立 sqlite 测试库并迁移 KV 表，测试结束还原运行时缓存。
func newSettingsTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "settings.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		ResetRuntimeCacheForTest()
		resetPullStrategyCache()
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	ResetRuntimeCacheForTest()
	resetPullStrategyCache()
}

// TestRuntimeSaveAndLoad 保存后缓存生效，重置缓存后从 KV 重载（UserSelected=true）。
func TestRuntimeSaveAndLoad(t *testing.T) {
	newSettingsTestEnv(t)

	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: `tcp://127.0.0.1:2375`, Kind: settingsdata.KindPodman,
	})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("RuntimeSave 不应报错: %v", err)
	}
	if strings.Compare(cfg.Endpoint, `tcp://127.0.0.1:2375`) != 0 || strings.Compare(cfg.Kind, settingsdata.KindPodman) != 0 {
		t.Errorf("保存结果 = %+v", cfg)
	}
	if !cfg.UserSelected {
		t.Error("保存后应标记 UserSelected")
	}

	// 内存缓存立即生效
	if got := RuntimeGet(); strings.Compare(got.Endpoint, cfg.Endpoint) != 0 || !got.UserSelected {
		t.Errorf("缓存读取异常: %+v", got)
	}

	// 重置缓存后从 KV 重载
	ResetRuntimeCacheForTest()
	reloaded := RuntimeGet()
	if strings.Compare(reloaded.Endpoint, cfg.Endpoint) != 0 || strings.Compare(reloaded.Kind, cfg.Kind) != 0 || !reloaded.UserSelected {
		t.Errorf("KV 重载异常: %+v", reloaded)
	}
}

// TestNormalizeEndpointAndKind 引擎类型与 socket 必须收敛为同一引擎。
func TestNormalizeEndpointAndKind(t *testing.T) {
	cases := []struct {
		endpoint string
		kind     string
		wantEP   string
		wantKind string
	}{
		{settingsdata.DefaultDockerEndpoint, settingsdata.KindLXC, settingsdata.DefaultLXCEndpoint, settingsdata.KindLXC},
		{settingsdata.DefaultLXCEndpoint, settingsdata.KindDocker, settingsdata.DefaultDockerEndpoint, settingsdata.KindDocker},
		{settingsdata.DefaultDockerEndpoint, ``, settingsdata.DefaultDockerEndpoint, settingsdata.KindDocker},
		{``, settingsdata.KindPodman, settingsdata.DefaultPodmanEndpoint, settingsdata.KindPodman},
		{`unix:///opt/custom/podman.sock`, ``, `unix:///opt/custom/podman.sock`, settingsdata.KindPodman},
		{`tcp://127.0.0.1:2375`, settingsdata.KindPodman, `tcp://127.0.0.1:2375`, settingsdata.KindPodman},
	}
	for _, tt := range cases {
		gotEP, gotKind, err := NormalizeEndpointAndKind(tt.endpoint, tt.kind)
		if err != nil {
			t.Fatalf(`NormalizeEndpointAndKind(%q,%q) 报错: %v`, tt.endpoint, tt.kind, err)
		}
		if strings.Compare(gotEP, tt.wantEP) != 0 || strings.Compare(gotKind, tt.wantKind) != 0 {
			t.Errorf(`NormalizeEndpointAndKind(%q,%q) = (%q,%q)，期望 (%q,%q)`,
				tt.endpoint, tt.kind, gotEP, gotKind, tt.wantEP, tt.wantKind)
		}
	}
	if _, _, err := NormalizeEndpointAndKind(settingsdata.DefaultDockerEndpoint, `rkt`); err == nil {
		t.Error(`非法引擎类型应报错`)
	}
}

// TestRuntimeSaveSwitchesSocketWithKind 切换类型时自动落对应默认 socket。
func TestRuntimeSaveSwitchesSocketWithKind(t *testing.T) {
	newSettingsTestEnv(t)

	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: settingsdata.DefaultDockerEndpoint, Kind: settingsdata.KindLXC,
	})
	if err != nil {
		t.Fatalf(`RuntimeSave 不应报错: %v`, err)
	}
	if strings.Compare(cfg.Endpoint, settingsdata.DefaultLXCEndpoint) != 0 || strings.Compare(cfg.Kind, settingsdata.KindLXC) != 0 {
		t.Errorf(`切到 LXC 后应保存 LXC socket，实际 %+v`, cfg)
	}
}

// TestLoadRuntimeSettingsRepairsKindEndpointMismatch 历史错配（Docker socket +
// kind=lxc）以 socket 为准修正类型，避免容器归属全部标成 LXC。
func TestLoadRuntimeSettingsRepairsKindEndpointMismatch(t *testing.T) {
	newSettingsTestEnv(t)
	raw := `{"endpoint":"` + settingsdata.DefaultDockerEndpoint + `","kind":"lxc","updated_at":1,"user_selected":true}`
	if err := kvrepo.New().SetValue(`system`, `system.docker_runtime`, raw, `json`); err != nil {
		t.Fatalf(`写 KV 失败: %v`, err)
	}

	ResetRuntimeCacheForTest()
	cfg := RuntimeGet()
	if strings.Compare(cfg.Endpoint, settingsdata.DefaultDockerEndpoint) != 0 || strings.Compare(cfg.Kind, settingsdata.KindDocker) != 0 {
		t.Errorf(`错配记录应按端点修正为 Docker，实际 %+v`, cfg)
	}
}

// TestRuntimeSaveInvalid 非法端点 / 非法类型报错；空端点恢复默认值。
func TestRuntimeSaveInvalid(t *testing.T) {
	newSettingsTestEnv(t)

	// 非法端点
	res, err := RuntimeSave(settingsdata.SaveRuntimeRequest{Endpoint: `ftp://127.0.0.1:2375`})
	if err == nil {
		t.Fatal("非法端点应报错")
	}
	if strings.Compare(res.Endpoint, settingsdata.DefaultDockerEndpoint) != 0 {
		t.Errorf("出错时应回显当前设置，实际 %+v", res)
	}

	// 非法类型
	_, err = RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: `tcp://127.0.0.1:2375`, Kind: `rkt`,
	})
	if err == nil || !strings.Contains(err.Error(), `不支持的容器引擎类型`) {
		t.Errorf("非法类型应报错，实际 %v", err)
	}

	// Linux 用户态 Kiri：连通也只能读，创建会 needs root，保存阶段拒绝
	_, err = RuntimeSave(settingsdata.SaveRuntimeRequest{
		Endpoint: `unix:///run/user/1004/kiri/docker.sock`, Kind: settingsdata.KindKiri,
	})
	if err == nil || !strings.Contains(err.Error(), `容器引擎不可用`) {
		t.Errorf("用户态 Kiri 应在保存阶段被拒绝，实际 %v", err)
	}

	// 空端点恢复默认值（类型随默认端点推断）
	cfg, err := RuntimeSave(settingsdata.SaveRuntimeRequest{})
	if err != nil {
		t.Fatalf("空端点应恢复默认值，实际 %v", err)
	}
	if strings.Compare(cfg.Endpoint, settingsdata.DefaultDockerEndpoint) != 0 || strings.Compare(cfg.Kind, settingsdata.KindDocker) != 0 {
		t.Errorf("默认值恢复异常: %+v", cfg)
	}
}

// TestLoadRuntimeSettingsBadJSON KV 记录损坏时回退默认值（不视为用户已选择）。
func TestLoadRuntimeSettingsBadJSON(t *testing.T) {
	newSettingsTestEnv(t)
	if err := kvrepo.New().SetValue(`system`, `system.docker_runtime`, `not-json{`, `json`); err != nil {
		t.Fatalf("写 KV 失败: %v", err)
	}

	ResetRuntimeCacheForTest()
	cfg := RuntimeGet()
	if strings.Compare(cfg.Endpoint, settingsdata.DefaultDockerEndpoint) != 0 || strings.Compare(cfg.Kind, settingsdata.KindDocker) != 0 {
		t.Errorf("坏 JSON 应回退默认值，实际 %+v", cfg)
	}
	if cfg.UserSelected {
		t.Error("坏 JSON 不应标记 UserSelected")
	}
}

// TestSetRuntimeDefaultsAndClone 默认值注入（类型推断）与副本独立性。
func TestSetRuntimeDefaultsAndClone(t *testing.T) {
	newSettingsTestEnv(t)

	// 类型留空按端点路径推断；冷缓存时 RuntimeGet 采用注入的默认值
	SetRuntimeDefaults(`unix:///opt/my-kiri/docker.sock`, ``)
	got := RuntimeGet()
	if strings.Compare(got.Endpoint, `unix:///opt/my-kiri/docker.sock`) != 0 || strings.Compare(got.Kind, settingsdata.KindKiri) != 0 {
		t.Errorf("默认值注入异常: %+v", got)
	}

	// 非法类型同样回退推断（注入值本身经 cloneRuntimeDefaults 校验，
	// RuntimeGet 已加载缓存后不再随注入变化——KV 设置优先，符合优先级约定）
	SetRuntimeDefaults(settingsdata.DefaultDockerEndpoint, `bogus`)
	if d := cloneRuntimeDefaults(); strings.Compare(d.Kind, settingsdata.KindDocker) != 0 {
		t.Errorf("非法类型应回退推断，实际 %+v", d)
	}

	// 副本独立：改写副本不影响后续读取
	clone := cloneRuntimeDefaults()
	clone.Endpoint = `tcp://127.0.0.1:9999`
	if again := cloneRuntimeDefaults(); strings.Compare(again.Endpoint, settingsdata.DefaultDockerEndpoint) != 0 {
		t.Errorf("副本应独立，实际 %+v", again)
	}
}
