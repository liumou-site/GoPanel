package store

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

func TestSQLiteDSNAddsBusyTimeout(t *testing.T) {
	got := sqliteDSN(filepath.Join(t.TempDir(), `gopanel.db`))
	if !strings.Contains(got, `_pragma=busy_timeout(5000)`) {
		t.Fatalf(`SQLite 应启用 busy_timeout，实际 %q`, got)
	}
	if !strings.Contains(got, `_txlock=immediate`) {
		t.Fatalf(`SQLite 事务应以 immediate 开局，避免读后写升级死锁，实际 %q`, got)
	}
	if strings.Contains(got, `journal_mode`) {
		t.Fatalf(`不应在 DSN 中逐连接设置 journal_mode，实际 %q`, got)
	}
}

func TestSQLiteDSNKeepsCallerPragmas(t *testing.T) {
	got := sqliteDSN(`file:test.db?_pragma=busy_timeout(1000)`)
	if strings.Count(got, `busy_timeout`) != 1 {
		t.Fatalf(`不应重复追加 busy_timeout，实际 %q`, got)
	}
}

func TestOpenSQLiteAppliesBusyTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), `gopanel.db`)
	db, err := Open(config.DB{Type: `sqlite`, Database: path})
	if err != nil {
		t.Fatalf(`打开数据库失败：%v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	var timeout int
	if err = db.Raw(`PRAGMA busy_timeout`).Scan(&timeout).Error; err != nil {
		t.Fatalf(`读取 busy_timeout 失败：%v`, err)
	}
	if timeout != sqliteBusyTimeoutMS {
		t.Fatalf(`busy_timeout 应为 %d，实际 %d`, sqliteBusyTimeoutMS, timeout)
	}
}
