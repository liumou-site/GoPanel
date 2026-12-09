package kv

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "kv.db")})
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

func TestKVCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 类型定义行（root）
	rootType := &kvdata.KV{Key: "system", Type: RootType, Value: "系统", ChildKeyType: "text", Sort: 1}
	if err := repo.Create(rootType); err != nil {
		t.Fatalf("创建类型定义失败: %v", err)
	}
	typeList, err := repo.TypeList()
	if err != nil || len(typeList) != 1 {
		t.Fatalf("类型定义列表异常: %d %v", len(typeList), err)
	}
	if !repo.IsRootType("root") {
		t.Fatal("IsRootType 判定错误")
	}

	// 业务 KV
	item := &kvdata.KV{Key: "system.cors", Type: "system", ChildKeyType: "json", Value: `{"enabled":true}`}
	if err := repo.Create(item); err != nil {
		t.Fatalf("创建 KV 失败: %v", err)
	}
	if item.Id == 0 {
		t.Fatal("创建后应回填 ID")
	}
	got, err := repo.GetByKey("system", "system.cors")
	if err != nil || strings.Compare(got.Value, `{"enabled":true}`) != 0 {
		t.Fatalf("GetByKey 异常: %+v %v", got, err)
	}

	// 更新
	got.Value = `{"enabled":false}`
	if err := repo.Update(got); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	got2, _ := repo.GetByKey("system", "system.cors")
	if strings.Compare(got2.Value, `{"enabled":false}`) != 0 {
		t.Fatalf("更新未生效: %+v", got2)
	}

	// 列表 + 关键字过滤（key 等值或 value LIKE）
	rows, page, err := repo.List("system", "enabled", 1, 10)
	if err != nil || len(rows) != 1 || page.Total != 1 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), page.Total, err)
	}
	rows, _, err = repo.List("system", "system.cors", 1, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("按 key 等值过滤异常: rows=%d err=%v", len(rows), err)
	}

	// 删除
	if err := repo.Delete(item.Id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := repo.Get(item.Id); err == nil {
		t.Fatal("删除后应查不到")
	}
}

// TestKVNotFoundSemantics 可选键未配置是正常状态：对外仍保持
// ErrRecordNotFound 语义（GetByKey），但 GetByKeyOptional / GetValue 吞掉它。
func TestKVNotFoundSemantics(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if _, err := repo.GetByKey(`nodeagent`, `apikey`); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("GetByKey 未找到应返回 ErrRecordNotFound，实际: %v", err)
	}
	if row, err := repo.GetByKeyOptional(`nodeagent`, `apikey`); err != nil || row != nil {
		t.Fatalf("GetByKeyOptional 未找到应返回 (nil, nil)，实际: %+v %v", row, err)
	}
	if value, ok, err := repo.GetValue(`nodeagent`, `node_uuid`); err != nil || ok || strings.Compare(value, ``) != 0 {
		t.Fatalf("GetValue 未找到应返回 (\"\", false, nil)，实际: %q %v %v", value, ok, err)
	}
}

func TestKVListToMap(t *testing.T) {
	repo := New()
	rows := []*kvdata.KV{
		{Key: "a", Value: "1"},
		{Key: "b", Value: "2"},
	}
	m := repo.ListToMap(rows)
	if strings.Compare(m["a"].Value, "1") != 0 || strings.Compare(m["b"].Value, "2") != 0 {
		t.Fatalf("ListToMap 异常: %+v", m)
	}
}
