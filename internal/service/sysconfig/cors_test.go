package sysconfig

import (
	"path/filepath"
	"strings"
	"testing"

	corsdata "cnb.cool/liumou178/GoPanel/internal/model/cors"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// CORS 生效优先级：后台覆盖(KV) > 启动默认；保存后立即生效并持久化。

func newCORSEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.ToSlash(filepath.Join(t.TempDir(), "cors.db"))})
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
}

func TestCORSEffectivePrecedence(t *testing.T) {
	newCORSEnv(t)
	SetCORSDefaults(corsdata.Config{Enabled: true, AllowOrigins: []string{"https://a.example.com"}})
	if strings.Compare(CORSSource(), CORSSourceDefault) != 0 {
		t.Fatal("未覆盖时应为 default 来源")
	}
	eff := EffectiveCORS()
	if !eff.Enabled || len(eff.AllowOrigins) != 1 || strings.Compare(eff.AllowOrigins[0], "https://a.example.com") != 0 {
		t.Fatalf("默认配置未生效: %+v", eff)
	}

	custom := corsdata.Config{
		Enabled:      true,
		AllowOrigins: []string{"https://b.example.com", "https://c.example.com"},
		AllowMethods: []string{"GET", "POST"},
	}
	if err := SaveCORS(custom); err != nil {
		t.Fatalf("保存覆盖失败: %v", err)
	}
	if strings.Compare(CORSSource(), CORSSourceCustom) != 0 {
		t.Fatal("覆盖后应为 custom 来源")
	}
	eff = EffectiveCORS()
	if len(eff.AllowOrigins) != 2 || strings.Compare(eff.AllowOrigins[0], "https://b.example.com") != 0 {
		t.Fatalf("覆盖配置未生效: %+v", eff)
	}
	if strings.Compare(eff.AllowMethods[0], "GET") != 0 {
		t.Fatalf("方法应保留: %+v", eff.AllowMethods)
	}

	// 重置后回到默认
	if err := ResetCORS(); err != nil {
		t.Fatalf("重置失败: %v", err)
	}
	if strings.Compare(CORSSource(), CORSSourceDefault) != 0 {
		t.Fatal("重置后应回到 default 来源")
	}
}

func TestCORSDefaultsNormalized(t *testing.T) {
	// 未显式配置方法时使用默认方法集
	SetCORSDefaults(corsdata.Config{Enabled: true, AllowOrigins: []string{"*"}})
	eff := CORSDefaults()
	if len(eff.AllowMethods) != 7 {
		t.Fatalf("默认方法集应有 7 项，实际 %d", len(eff.AllowMethods))
	}
}

func TestCORSCredentialsWildcardExclusive(t *testing.T) {
	// 通配来源 `*` 与携带凭证互斥：同时出现时强制关闭凭证
	SetCORSDefaults(corsdata.Config{Enabled: true, AllowOrigins: []string{"*"}, AllowCredentials: true})
	eff := CORSDefaults()
	if eff.AllowCredentials {
		t.Fatal("来源为 `*` 时不允许携带凭证")
	}

	// 显式来源仍可携带凭证
	SetCORSDefaults(corsdata.Config{Enabled: true, AllowOrigins: []string{"https://a.example.com"}, AllowCredentials: true})
	eff = CORSDefaults()
	if !eff.AllowCredentials {
		t.Fatal("显式来源应保留凭证配置")
	}

	// 子域通配同样回显具体 Origin，可携带凭证
	SetCORSDefaults(corsdata.Config{Enabled: true, AllowOrigins: []string{"*.example.com"}, AllowCredentials: true})
	eff = CORSDefaults()
	if !eff.AllowCredentials {
		t.Fatal("子域通配来源应保留凭证配置")
	}
}
