package store

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// TestSQLiteWALEnabled 文件型 SQLite 建连后应处于 WAL 模式（读写互不阻塞）。
func TestSQLiteWALEnabled(t *testing.T) {
	db, err := Open(config.DB{Type: config.DriverSQLite, Database: filepath.Join(t.TempDir(), "wal.db")})
	if err != nil {
		t.Fatalf(`连接 SQLite 失败: %v`, err)
	}
	var mode string
	if err = db.Raw(`PRAGMA journal_mode`).Scan(&mode).Error; err != nil {
		t.Fatalf(`读取 journal_mode 失败: %v`, err)
	}
	if !strings.EqualFold(mode, `wal`) {
		t.Fatalf(`文件库应启用 WAL，实际 %q`, mode)
	}
}

// TestSQLiteMemorySkipsWAL 内存库不支持 WAL，初始化不应报错也不应改变模式。
func TestSQLiteMemorySkipsWAL(t *testing.T) {
	db, err := Open(config.DB{Type: config.DriverSQLite, Database: `:memory:`})
	if err != nil {
		t.Fatalf(`连接内存 SQLite 失败: %v`, err)
	}
	var mode string
	if err = db.Raw(`PRAGMA journal_mode`).Scan(&mode).Error; err != nil {
		t.Fatalf(`读取 journal_mode 失败: %v`, err)
	}
	if strings.EqualFold(mode, `wal`) {
		t.Fatalf(`内存库不应启用 WAL，实际 %q`, mode)
	}
}
