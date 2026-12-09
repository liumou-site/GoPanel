package configpath

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 服务路径：键生成、文件归类、默认值、KV 存取与生效路径。

func newEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.ToSlash(filepath.Join(t.TempDir(), "cp.db"))})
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

func TestServerAndPathKinds(t *testing.T) {
	if len(ServerKinds()) != 3 || len(PathKinds()) != 2 {
		t.Fatalf("服务与路径类型数异常: %v %v", ServerKinds(), PathKinds())
	}
}

func TestPathKeyAndClassify(t *testing.T) {
	if got := PathKey(ServerKindNginx, PathKindConfig); strings.Compare(got, "nginx.config") != 0 {
		t.Fatalf("PathKey = %q", got)
	}
	// classifyByFileName：按扩展名归属服务类型（以 .conf 结尾 → nginx，其余 → caddy）
	cases := map[string]string{
		"nginx.conf":     ServerKindNginx,
		"default.conf":   ServerKindNginx,
		"gopanel.conf":   ServerKindNginx,
		"nginx.conf.bak": ServerKindCaddy, // 非 .conf 结尾归 caddy
		"index.html":     ServerKindCaddy,
		"404.html":       ServerKindCaddy,
		"other.txt":      ServerKindCaddy,
		"nginx":          ServerKindCaddy,
	}
	for name, want := range cases {
		if got := classifyByFileName(name); strings.Compare(got, want) != 0 {
			t.Errorf("classifyByFileName(%q) = %q, 期望 %q", name, got, want)
		}
	}
}

func TestDefaultPathsContainNginxAndCaddy(t *testing.T) {
	defs := defaultPaths()
	for _, kind := range ServerKinds() {
		for _, pk := range PathKinds() {
			if strings.Compare(defs[PathKey(kind, pk)], "") == 0 {
				t.Errorf("默认路径缺少 %s.%s", kind, pk)
			}
		}
	}
}

func TestSaveAndEffectivePaths(t *testing.T) {
	newEnv(t)
	paths := map[string]string{
		PathKey(ServerKindNginx, PathKindConfig): "/etc/nginx/custom.conf",
	}
	autoDetect := false
	if err := SaveConfigPaths(paths, &autoDetect); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	eff := EffectivePaths()
	if strings.Compare(eff.Nginx.ConfigDir, "") == 0 || strings.Compare(eff.Caddy.ConfigDir, "") == 0 {
		t.Fatalf("生效路径不应为空: %+v", eff)
	}
	if err := ResetConfigPaths(); err != nil {
		t.Fatalf("重置失败: %v", err)
	}
	if got := CustomPath(ServerKindNginx, PathKindConfig); strings.Compare(got, "") != 0 {
		t.Fatalf("重置后自定义路径应为空: %q", got)
	}
}
