package bastionwatermark

import (
	"path/filepath"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "bastionwatermark.db")})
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

func TestWatermarkGetOrCreate(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 空表：落库默认值
	seed, err := repo.GetOrCreate()
	if err != nil {
		t.Fatalf("GetOrCreate 失败: %v", err)
	}
	def := bastiondata.DefaultWatermark()
	if seed.Id == 0 || !seed.Enabled || strings.Compare(seed.Text, def.Text) != 0 || strings.Compare(seed.Style, def.Style) != 0 {
		t.Fatalf("默认值异常: %+v", seed)
	}

	// 再次读取：返回同一行，不重复创建
	again, err := repo.GetOrCreate()
	if err != nil || again.Id != seed.Id {
		t.Fatalf("第二次读取异常: %v %+v", err, again)
	}
}

func TestWatermarkSave(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 无记录：Create 路径
	m := &bastiondata.WatermarkSetting{Enabled: true, Text: "audit", Opacity: 20, FontSize: 18, Style: bastiondata.WatermarkStyleTile}
	if err := repo.Save(m); err != nil {
		t.Fatalf("Save(新建) 失败: %v", err)
	}
	if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
		t.Fatalf("Save(新建) 未回填主键/时间戳: %+v", m)
	}

	// 已有记录：Save 更新路径
	m.Text = "changed"
	if err := repo.Save(m); err != nil {
		t.Fatalf("Save(更新) 失败: %v", err)
	}
	got, err := repo.GetOrCreate()
	if err != nil || strings.Compare(got.Text, "changed") != 0 || strings.Compare(got.Style, bastiondata.WatermarkStyleTile) != 0 {
		t.Fatalf("更新未生效: %v %+v", err, got)
	}
}
