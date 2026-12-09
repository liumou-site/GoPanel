package dnsaccount

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "dns.db")})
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

func TestDNSAccount(t *testing.T) {
	newTestEnv(t)
	repo := New()
	a := &dnsaccountdata.Account{Name: "aliyun-1", Provider: "aliyun", AccessKey: "LTAI-test", Enabled: "on"}
	if err := repo.Create(a); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	got, err := repo.GetBy(&dnsaccountdata.QueryRequest{Uuid: a.Uuid})
	if err != nil || strings.Compare(got.Name, "aliyun-1") != 0 {
		t.Fatalf("查询异常: %v", err)
	}
	n, err := repo.CountEnabled("aliyun")
	if err != nil || n != 1 {
		t.Fatalf("启用计数异常: n=%d err=%v", n, err)
	}
	rows, total, err := repo.List(&dnsaccountdata.QueryRequest{Provider: strPtr("aliyun"), Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("按厂商查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if err := repo.DeleteByUuid(a.Uuid); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}

func strPtr(v string) *string { return &v }

// 连接状态回写与全量列举（后台定时检测依赖）。
func TestUpdateConnStatusAndListAll(t *testing.T) {
	newTestEnv(t)
	repo := New()
	a := &dnsaccountdata.Account{Name: "conn-1", Provider: "alidns", AccessKey: "ak", AccessSecret: "sk", Enabled: "on"}
	if err := repo.Create(a); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if err := repo.UpdateConnStatus(&dnsaccountdata.ConnStatusParams{
		Uuid: a.Uuid, Status: dnsaccountdata.ConnStatusOK, Message: "连接成功", Latency: 12, Checked: 1700000000,
	}); err != nil {
		t.Fatalf("回写状态失败: %v", err)
	}
	got, err := repo.GetBy(&dnsaccountdata.QueryRequest{Uuid: a.Uuid})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if strings.Compare(got.ConnStatus, dnsaccountdata.ConnStatusOK) != 0 || strings.Compare(got.ConnMessage, "连接成功") != 0 || got.ConnLatency != 12 || got.ConnChecked != 1700000000 {
		t.Fatalf("状态未正确落库: %+v", got)
	}
	if strings.Compare(got.AccessSecret, "sk") != 0 {
		t.Fatalf("回写状态不应覆盖凭据: %q", got.AccessSecret)
	}
	rows, err := repo.ListAll()
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListAll 异常: len=%d err=%v", len(rows), err)
	}
	if err := repo.UpdateConnStatus(&dnsaccountdata.ConnStatusParams{
		Uuid: "not-exist", Status: dnsaccountdata.ConnStatusFail,
	}); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf("未知账号应返回 ErrNotFound: %v", err)
	}
}
