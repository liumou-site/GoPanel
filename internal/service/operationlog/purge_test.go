package operationlog

import (
	"path/filepath"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestPurgeDefaultDeletesExpiredLogs(t *testing.T) {
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `purge.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
	old := uint(time.Now().AddDate(0, 0, -400).Unix())
	recent := uint(time.Now().Unix())
	rows := []ngingdata.OperationLog{
		{Category: `write`, Action: `other`, Status: 200, Success: `Y`, Created: old},
		{Category: `write`, Action: `other`, Status: 200, Success: `Y`, Created: recent},
	}
	if err = db.Create(&rows).Error; err != nil {
		t.Fatalf(`写入日志失败: %v`, err)
	}
	s := &Service{}
	s.PurgeDefault()
	var count int64
	if err = db.Model(&ngingdata.OperationLog{}).Count(&count).Error; err != nil {
		t.Fatalf(`统计日志失败: %v`, err)
	}
	if count == 0 {
		t.Fatal(`保留期内的日志不应被清理`)
	}
	var oldCount int64
	_ = db.Model(&ngingdata.OperationLog{}).Where(`created = ?`, old).Count(&oldCount).Error
	if oldCount != 0 {
		t.Fatal(`超过保留期的日志应被清理`)
	}
}
