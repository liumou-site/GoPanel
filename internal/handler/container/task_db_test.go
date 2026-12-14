// task_db_test.go 为任务型接口准备最小测试数据库（任务表 + 临时日志目录）。
package container

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/tasklog"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupTaskDB 打开临时 SQLite 并只迁移任务表。
// 构建缓存清理等接口已改为后台任务，创建任务必须能落库；没有库时只会拿到
// 「数据库尚未初始化」，测不到接口本身的分支。
func setupTaskDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `task.db`)})
	if err != nil {
		t.Fatalf(`打开测试库失败: %v`, err)
	}
	if err := db.AutoMigrate(&taskdata.Task{}); err != nil {
		t.Fatalf(`迁移任务表失败: %v`, err)
	}
	store.SetDefault(db)
	// 任务日志写临时目录，别把 .task 文件落到仓库工作目录
	tasklog.SetDir(t.TempDir())
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		store.SetDefault(nil)
		tasklog.SetDir(``)
	})
}
