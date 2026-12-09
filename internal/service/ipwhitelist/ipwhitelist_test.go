package ipwhitelist

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// KV 存储的加载/保存/放行判定（sqlite 临时库），以及纯规则判定函数。

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.ToSlash(filepath.Join(t.TempDir(), "ipw.db"))})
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

func TestSaveLoadEntries(t *testing.T) {
	newTestEnv(t)
	entries := []Entry{
		{IP: "10.0.0.1", Remark: "gw", Created: 1},
		{IP: "192.168.1.0/24", Remark: "lan", Created: 2},
	}
	if err := SaveEntries(entries); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got, err := LoadEntries()
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(got) != 2 || strings.Compare(got[0].IP, "10.0.0.1") != 0 || strings.Compare(got[1].IP, "192.168.1.0/24") != 0 {
		t.Fatalf("条目不一致: %+v", got)
	}
	if !IsLoaded() {
		t.Fatal("保存后应已加载内存缓存")
	}
}

func TestIsAllowedRules(t *testing.T) {
	// 空名单放行
	if !isAllowed("10.0.0.9", nil) {
		t.Fatal("空名单应放行")
	}
	rules := parseRules([]Entry{
		{IP: "10.0.0.5"},
		{IP: "192.168.1.0/24"},
	})
	cases := []struct {
		ip string
		ok bool
	}{
		{"10.0.0.5", true},
		{"10.0.0.6", false},
		{"192.168.1.100", true},
		{"192.168.2.1", false},
		{"not-an-ip", false},
	}
	for _, c := range cases {
		if got := isAllowed(c.ip, rules); got != c.ok {
			t.Errorf("isAllowed(%q) = %v, 期望 %v", c.ip, got, c.ok)
		}
	}
}

func TestIsExemptPath(t *testing.T) {
	// 仅健康检查豁免（负载均衡 / 监控探活）
	exempt := []string{"/healthz", "/healthz/"}
	for _, p := range exempt {
		if !IsExemptPath(p) {
			t.Errorf("%q 应豁免白名单", p)
		}
	}
	// 其余路径（含登录与历史旧路径）一律走白名单检查
	notExempt := []string{"/login", "/setup", "/logout", "/api/auth/login", "/api/upstream", "/"}
	for _, p := range notExempt {
		if IsExemptPath(p) {
			t.Errorf("%q 不应豁免", p)
		}
	}
}
