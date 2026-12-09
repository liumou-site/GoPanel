// settings_test.go 数据共享设置：默认开启、保存后缓存生效。
package datashare

import (
	"path/filepath"
	"strings"
	"testing"

	sharedata "cnb.cool/liumou178/GoPanel/internal/model/datashare"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newTestEnv 建库 + 迁移并清空设置缓存。
func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "share.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	settingsMu.Lock()
	settingsCache, settingsLoaded = nil, false
	settingsMu.Unlock()
}

// TestSettingsDefaultShareEnabled 从未保存过时默认参与数据共享。
func TestSettingsDefaultShareEnabled(t *testing.T) {
	newTestEnv(t)
	cfg := SettingsGet()
	if !cfg.Share {
		t.Fatal("默认应参与数据共享")
	}
	if strings.Compare(cfg.RemoteURL, config.DefaultStatisticsURL) != 0 {
		t.Fatalf("默认上报地址应为 %s，实际 %s", config.DefaultStatisticsURL, cfg.RemoteURL)
	}
}

// TestSettingsSave 保存后立即生效（关闭共享 / 改地址）。
func TestSettingsSave(t *testing.T) {
	newTestEnv(t)
	saved, err := SettingsSave(&sharedata.SaveRequest{Share: false, RemoteURL: `https://stat.example.com/`})
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if saved.Share || strings.Compare(saved.RemoteURL, `https://stat.example.com`) != 0 {
		t.Fatalf("保存结果不符合预期: %+v", saved)
	}
	if got := SettingsGet(); got.Share {
		t.Fatal("保存后缓存应立即生效（应为关闭）")
	}
}
