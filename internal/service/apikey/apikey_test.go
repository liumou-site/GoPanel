package apikey

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestValidateWhitelist(t *testing.T) {
	// 空白名单：拒绝（每个 Key 必须绑定来源限制）
	if err := ValidateWhitelist(nil); err == nil {
		t.Fatalf(`空白名单应报错`)
	}
	// 任意地址：拒绝
	for _, bad := range []string{`0.0.0.0/0`, `::/0`, `0.0.0.0`, `::`} {
		if err := ValidateWhitelist([]string{bad}); err == nil {
			t.Fatalf(`%s 应被拒绝（等价于不限制来源）`, bad)
		}
	}
	// 非法格式：拒绝
	for _, bad := range []string{`abc`, `1.2.3.4/33`, `1.2.3.999`, `10.0.0.0/8 extra`} {
		if err := ValidateWhitelist([]string{bad}); err == nil {
			t.Fatalf(`%s 应被拒绝（非法格式）`, bad)
		}
	}
	// 合法列表：单 IP 与 CIDR 混合
	if err := ValidateWhitelist([]string{`192.168.1.10`, `10.0.0.0/8`, `fd00::5`}); err != nil {
		t.Fatalf(`合法白名单不应报错: %v`, err)
	}
}

func TestIPAllowed(t *testing.T) {
	list := []string{`192.168.1.10`, `10.0.0.0/8`}
	cases := map[string]bool{
		`192.168.1.10`: true,  // 精确命中
		`192.168.1.11`: false, // 未命中
		`10.20.30.40`:  true,  // CIDR 命中
		`11.0.0.1`:     false, // CIDR 未命中
		`not-an-ip`:    false, // 客户端 IP 非法
	}
	for ip, want := range cases {
		if got := ipAllowed(list, ip); got != want {
			t.Fatalf(`ipAllowed(%s) = %v, 期望 %v`, ip, got, want)
		}
	}
}

func TestVerifyRequiresEnabledKeyAndWhitelist(t *testing.T) {
	setCacheForTest(&state{
		Enabled: true,
		Keys: []Key{{
			ID: `k1`, Key: KeyPrefix + `secret`, Enabled: true,
			Whitelist: []string{`192.168.1.10`}, CreatedBy: `1`,
		}},
	})

	if id, ok := VerifyIdentity(KeyPrefix+`secret`, `192.168.1.10`); !ok || id.User != `1` {
		t.Fatalf(`命中白名单的启用 Key 应通过且归属用户 1，实际 %+v ok=%v`, id, ok)
	}
	if _, ok := VerifyIdentity(KeyPrefix+`secret`, `1.2.3.4`); ok {
		t.Fatalf(`白名单外的 IP 不应通过`)
	}
	if _, ok := VerifyIdentity(KeyPrefix+`other`, `192.168.1.10`); ok {
		t.Fatalf(`不存在的 Key 不应通过`)
	}

	// 总开关关闭：全部拒绝
	mu.Lock()
	st := &state{Enabled: false, Keys: cache.Keys}
	mu.Unlock()
	setCacheForTest(st)
	if _, ok := VerifyIdentity(KeyPrefix+`secret`, `192.168.1.10`); ok {
		t.Fatalf(`总开关关闭时不应通过`)
	}

	// Key 停用：拒绝
	setCacheForTest(&state{Enabled: true, Keys: []Key{{ID: `k1`, Key: KeyPrefix + `secret`, Enabled: false, Whitelist: []string{`192.168.1.10`}}}})
	if _, ok := VerifyIdentity(KeyPrefix+`secret`, `192.168.1.10`); ok {
		t.Fatalf(`停用的 Key 不应通过`)
	}
}

func TestNormalizeWhitelistDedupes(t *testing.T) {
	got := normalizeWhitelist([]string{` 1.2.3.4 `, `1.2.3.4`, ``, `10.0.0.0/8`})
	if len(got) != 2 || strings.Compare(got[0], `1.2.3.4`) != 0 || strings.Compare(got[1], `10.0.0.0/8`) != 0 {
		t.Fatalf(`去重结果不符: %v`, got)
	}
}

// TestSnapshotIsolatedFromCache 快照必须是独立副本：
// 鉴权路径在锁外遍历快照，若与写入侧共用同一份切片，会读到正在被修改的
// 数据（并发读写切片属于数据竞争，最坏情况直接 fatal）。这里只验证副本
// 语义，不依赖库里的真实数据。
func TestSnapshotIsolatedFromCache(t *testing.T) {
	seed := &state{Enabled: true, Keys: []Key{{ID: `1`, Key: `gpk_seed`, Whitelist: []string{`192.0.2.1`}}}}
	setCacheForTest(seed)
	t.Cleanup(func() {
		setCacheForTest(nil)
	})

	first := snapshot()
	if first == seed {
		t.Fatal(`snapshot 不应直接返回缓存指针`)
	}
	first.Keys[0].Whitelist[0] = `0.0.0.0`
	first.Keys[0].Key = `gpk_tampered`

	second := snapshot()
	if strings.Compare(second.Keys[0].Whitelist[0], `192.0.2.1`) != 0 || strings.Compare(second.Keys[0].Key, `gpk_seed`) != 0 {
		t.Fatalf(`修改快照污染了缓存：%+v`, second.Keys[0])
	}
}

// setCacheForTest 注入常驻快照：cacheAt 置零表示不参与 TTL 回读，
// 避免前一个用例写库留下的时间戳把注入值当成过期数据。
func setCacheForTest(st *state) {
	mu.Lock()
	cache, cacheAt = st, time.Time{}
	mu.Unlock()
}

// newAPIKeyTestDB 建库 + 迁移，并把进程缓存清空。
func newAPIKeyTestDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "apikey.db")})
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
	setCacheForTest(nil)
}

// TestSnapshotReloadsAfterTTL 命令行直接写库后，运行中的服务在 TTL 内看到新状态。
func TestSnapshotReloadsAfterTTL(t *testing.T) {
	newAPIKeyTestDB(t)
	if err := SetEnabled(true); err != nil {
		t.Fatalf("开启失败: %v", err)
	}
	// 模拟另一个进程把总开关改回关闭：本进程缓存仍是 true
	seed := &state{Enabled: true, Keys: []Key{}}
	if err := saveState(&state{Enabled: false, Keys: []Key{}}); err != nil {
		t.Fatalf("写库失败: %v", err)
	}
	mu.Lock()
	cache, cacheAt = seed, time.Now().Add(-cacheTTL-time.Second)
	mu.Unlock()

	if Enabled() {
		t.Fatal("超过 TTL 后应回读数据库，看到关闭状态")
	}
	// 回读后缓存时间戳应刷新，紧接着的第二次调用不再打库也能保持一致
	if Enabled() {
		t.Fatal("回读后状态应保持关闭")
	}
}
