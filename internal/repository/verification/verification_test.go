package verification

import (
	"path/filepath"
	"testing"

	ngingdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nging"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"gorm.io/gorm"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "verification.db")})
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

func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("获取数据库失败: %v", err)
	}
	return db
}

func TestVerificationListAndDelete(t *testing.T) {
	newTestEnv(t)
	repo := New()

	code := &ngingdata.CodeVerification{Code: "123456", SendTo: "user@example.com", Used: 0}
	if err := mustDB(t).Create(code).Error; err != nil {
		t.Fatalf("写入验证码失败: %v", err)
	}
	logEntry := &ngingdata.SendingLog{
		SourceType: "code_verification",
		SourceId:   code.Id,
		Method:     "mail",
		To:         "user@example.com",
		Status:     "success",
		Content:    "验证码 123456",
	}
	if err := mustDB(t).Create(logEntry).Error; err != nil {
		t.Fatalf("写入发送日志失败: %v", err)
	}

	// 列表（JOIN 发送日志）
	rows, page, err := repo.List(Filter{Q: "123456"}, 1, 10)
	if err != nil || len(rows) != 1 || page.Total != 1 {
		t.Fatalf("列表异常: rows=%d total=%d err=%v", len(rows), page.Total, err)
	}
	if rows[0]["content"] != "验证码 123456" {
		t.Fatalf("JOIN 内容缺失: %+v", rows[0])
	}

	// 详情
	detail, err := repo.Detail(uint64(code.Id))
	if err != nil || detail["code"] != "123456" {
		t.Fatalf("详情异常: %+v %v", detail, err)
	}

	// 按发送状态过滤
	ok, _, err := repo.List(Filter{SendStatus: "success"}, 1, 10)
	if err != nil || len(ok) != 1 {
		t.Fatalf("按状态过滤异常: %d %v", len(ok), err)
	}

	// 删除验证码及关联日志
	if err := repo.DeleteWithLogs(uint64(code.Id)); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	var remain int64
	mustDB(t).Model(&ngingdata.SendingLog{}).Count(&remain)
	if remain != 0 {
		t.Fatalf("关联日志应一并删除，剩余 %d", remain)
	}
}
