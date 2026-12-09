package certificate

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "cert.db")})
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

func TestCertificate(t *testing.T) {
	newTestEnv(t)
	repo := New()
	c := &certificatedata.Certificate{Name: "example.com", Source: "manual", Domains: "example.com,www.example.com"}
	if err := repo.Create(c); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	got, err := repo.GetBy(&certificatedata.QueryRequest{Uuid: c.Uuid})
	if err != nil || strings.Compare(got.Name, "example.com") != 0 {
		t.Fatalf("查询异常: %v", err)
	}
	rows, total, err := repo.List(&certificatedata.QueryRequest{Keyword: "example", Page: 1, Size: 10})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("关键词查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	all, err := repo.ListAll()
	if err != nil || len(all) != 1 {
		t.Fatalf("ListAll 异常: len=%d err=%v", len(all), err)
	}
	if err := repo.DeleteByUuid(c.Uuid); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}

func TestListExpiringAndNameMap(t *testing.T) {
	newTestEnv(t)
	repo := New()
	now := time.Now().Unix()
	cases := []*certificatedata.Certificate{
		{Name: "expired", NotAfter: uint(now - 2*86400)},
		{Name: "soon", NotAfter: uint(now + 2*86400)},
		{Name: "far", NotAfter: uint(now + 60*86400)},
		{Name: "never", NotAfter: 0},
	}
	for _, m := range cases {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
	}

	rows, err := repo.ListExpiring(7, 5)
	if err != nil || len(rows) != 2 {
		t.Fatalf("到期查询异常: rows=%d err=%v", len(rows), err)
	}
	// 按到期时间升序：已过期的排在最前
	if strings.Compare(rows[0].Name, "expired") != 0 || strings.Compare(rows[1].Name, "soon") != 0 {
		t.Fatalf("到期排序异常: %s, %s", rows[0].Name, rows[1].Name)
	}
	limited, err := repo.ListExpiring(7, 1)
	if err != nil || len(limited) != 1 || strings.Compare(limited[0].Name, "expired") != 0 {
		t.Fatalf("条数限制异常: rows=%d err=%v", len(limited), err)
	}

	names, err := repo.NameMap()
	if err != nil || len(names) != len(cases) {
		t.Fatalf("名称映射异常: len=%d err=%v", len(names), err)
	}
	if strings.Compare(names[cases[2].Uuid], "far") != 0 {
		t.Fatalf("名称映射内容异常: %q", names[cases[2].Uuid])
	}
}
