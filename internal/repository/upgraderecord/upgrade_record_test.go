package upgraderecord

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "upgraderecord.db")})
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

func TestUpgradeRecordCRUDAndPage(t *testing.T) {
	newTestEnv(t)
	repo := New()

	now := time.Now().Unix()
	rows := []*upgradedata.UpgradeRecord{
		{Channel: `dev`, Action: upgradedata.RecordActionDownload, Source: upgradedata.RecordSourceAuto, FromVersion: `0.13.51`, ToVersion: `0.13.52`, Success: true, Message: `闲时自动下载`, Created: now - 7200},
		{Channel: `dev`, Action: upgradedata.RecordActionApply, Source: upgradedata.RecordSourceAuto, FromVersion: `0.13.51`, ToVersion: `0.13.52`, Success: true, Message: `重启生效`, Created: now - 3600},
		{Channel: `stable`, Action: upgradedata.RecordActionRollback, Source: upgradedata.RecordSourceManual, Success: true, Message: `手动回滚`, Created: now},
	}
	for _, m := range rows {
		if err := repo.Add(m); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
	}

	// 未传 Created 自动补当前时间
	auto := &upgradedata.UpgradeRecord{Action: upgradedata.RecordActionApply, Source: upgradedata.RecordSourceManual, Success: true}
	if err := repo.Add(auto); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if auto.Created == 0 {
		t.Fatalf("Add 未自动填充 Created")
	}

	// 全量列表（created DESC：最近发生的在前）
	all, page, err := repo.List(&upgradedata.UpgradeRecordListParams{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(all) != 4 || page.Total != 4 {
		t.Fatalf("全量列表 = %d 条 (total %d), want 4", len(all), page.Total)
	}
	if strings.Compare(all[0].Action, upgradedata.RecordActionRollback) != 0 {
		t.Fatalf("排序应为 created DESC，首条 = %s", all[0].Action)
	}

	// 分页：每页 2 条 → 2 页
	p1, p1Meta, err := repo.List(&upgradedata.UpgradeRecordListParams{Page: 1, Size: 2})
	if err != nil || len(p1) != 2 {
		t.Fatalf("第 1 页 = %d 条, err %v, want 2", len(p1), err)
	}
	if p1Meta.Pages != 2 {
		t.Fatalf("总页数 = %d, want 2", p1Meta.Pages)
	}
	p2, _, err := repo.List(&upgradedata.UpgradeRecordListParams{Page: 2, Size: 2})
	if err != nil || len(p2) != 2 {
		t.Fatalf("第 2 页 = %d 条, err %v, want 2", len(p2), err)
	}
	if strings.Compare(p1[0].Action+p1[1].Action, p2[0].Action+p2[1].Action) == 0 {
		t.Fatalf("两页内容不应相同")
	}

	// 过滤：按动作 / 来源 / 通道
	byAction, meta, err := repo.List(&upgradedata.UpgradeRecordListParams{Action: upgradedata.RecordActionApply, Page: 1, Size: 10})
	if err != nil || len(byAction) != 2 || meta.Total != 2 {
		t.Fatalf("按动作过滤 = %d 条 (total %d), err %v, want 2", len(byAction), meta.Total, err)
	}
	bySource, _, err := repo.List(&upgradedata.UpgradeRecordListParams{Source: upgradedata.RecordSourceAuto, Page: 1, Size: 10})
	if err != nil || len(bySource) != 2 {
		t.Fatalf("按来源过滤 = %d 条, err %v, want 2", len(bySource), err)
	}
	byChannel, _, err := repo.List(&upgradedata.UpgradeRecordListParams{Channel: `stable`, Page: 1, Size: 10})
	if err != nil || len(byChannel) != 1 {
		t.Fatalf("按通道过滤 = %d 条, err %v, want 1", len(byChannel), err)
	}

	// 非法过滤取值被归一化清空（等价不过滤）
	if _, meta, err = repo.List(&upgradedata.UpgradeRecordListParams{Action: `hack`, Page: 1, Size: 10}); err != nil || meta.Total != 4 {
		t.Fatalf("非法动作应被清空 (total %d), err %v, want 4", meta.Total, err)
	}
}

func TestUpgradeRecordParamsNormalize(t *testing.T) {
	params := &upgradedata.UpgradeRecordListParams{Page: -1, Size: 9999, Action: `bad`, Source: `bad`}
	params.Normalize()
	if params.Page != 1 || params.Size != upgradedata.RecordMaxPageSize {
		t.Fatalf("分页未归一化: %+v", params)
	}
	if strings.Compare(params.Action, ``) != 0 || strings.Compare(params.Source, ``) != 0 {
		t.Fatalf("非法过滤项应清空: %+v", params)
	}
}
