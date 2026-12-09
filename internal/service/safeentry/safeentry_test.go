package safeentry

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 安全入口：路径生成/规范化/保留路径/安装检查（纯内存，无系统依赖）。

func TestGenerateSafeEntryPath(t *testing.T) {
	p := GenerateSafeEntryPath()
	if len(p) < 6 || len(p) > 32 {
		t.Fatalf("生成路径长度应在 6-32 位: %q", p)
	}
	for reserved := range safeEntryReservedPaths() {
		if strings.Compare(p, reserved) == 0 {
			t.Fatalf("生成路径不应与保留路径冲突: %q", p)
		}
	}
}

func TestNormalizeSafeEntryPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"/guard42", "guard42", false},
		{"guard42", "guard42", false},
		{"/login", "", true},
		{"/setup", "", true},
		{"/logout", "", true},
		{"", "", true},
		{"/guard", "", true},      // 过短（<6 位）
		{"/with space", "", true}, // 非法字符
		{"/UPPER", "", true},      // 非法字符
	}
	for _, c := range cases {
		got, err := NormalizeSafeEntryPath(c.in)
		if (err != nil) != c.err {
			t.Errorf("NormalizeSafeEntryPath(%q) err=%v, 期望 err=%v", c.in, err, c.err)
			continue
		}
		if !c.err && strings.Compare(got, c.want) != 0 {
			t.Errorf("NormalizeSafeEntryPath(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

func TestPendingInstallPath(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/index", "/setup"} {
		if !isPendingInstallPath(p) {
			t.Errorf("%q 应判定为待安装路径", p)
		}
	}
	for _, p := range []string{"/login", "/guard42", "/api/upstream", "/install"} {
		if isPendingInstallPath(p) {
			t.Errorf("%q 不应判定为待安装路径", p)
		}
	}
}

func TestInstallChecker(t *testing.T) {
	installed := false
	SetSafeEntryInstallChecker(func() bool { return installed })
	if Installed() {
		t.Fatal("安装检查器返回 false 时应判定未安装")
	}
	installed = true
	if !Installed() {
		t.Fatal("安装检查器返回 true 时应判定已安装")
	}
}

func TestReservedPaths(t *testing.T) {
	reserved := safeEntryReservedPaths()
	for _, p := range []string{"login", "setup", "logout", "api"} {
		if _, ok := reserved[p]; !ok {
			t.Errorf("保留路径缺少 %q", p)
		}
	}
}

// TestSafeEntryCacheReloadsExternalWrite 模拟 `gopanel -sd`：另一个进程直接写 KV。
// 缓存有效期内沿用内存值，TTL 到期后必须回读到新值——这样关闭安全入口
// 才能「实时生效、无需重启服务」。
func TestSafeEntryCacheReloadsExternalWrite(t *testing.T) {
	oldTTL := safeEntryCacheTTL
	t.Cleanup(func() {
		safeEntryCacheTTL = oldTTL
		ResetSafeEntryCacheForTest()
	})

	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `entry.db`)})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	store.SetDefault(db)
	ResetSafeEntryCacheForTest()

	if _, err := SafeEntry.SetEnabled(true); err != nil {
		t.Fatalf("启用安全入口失败: %v", err)
	}
	if !SafeEntry.Enabled() {
		t.Fatal("启用后应处于开启状态")
	}

	// 另一进程（-sd）直接改 KV，不经过本进程的内存缓存
	raw := `{"enabled":false,"path":"abcdefghjk","updatedAt":1}`
	if err := kvrepo.New().SetValue(safeEntryKVType, safeEntryKVKey, raw, `json`); err != nil {
		t.Fatalf("外部写入 KV 失败: %v", err)
	}

	// 缓存未过期：继续使用内存里的旧值
	safeEntryCacheTTL = time.Hour
	if !SafeEntry.Enabled() {
		t.Fatal("TTL 内应继续使用缓存（不应立刻回读）")
	}

	// TTL 到期（置 0 等价于已过期）：回读 KV，读到外部关闭结果
	safeEntryCacheTTL = 0
	if SafeEntry.Enabled() {
		t.Fatal("TTL 到期后应回读 KV 并读到「已关闭」")
	}
	if got := SafeEntry.Path(); strings.Compare(got, `abcdefghjk`) != 0 {
		t.Fatalf("回读后的路径应来自 KV，实际 %q", got)
	}
}
