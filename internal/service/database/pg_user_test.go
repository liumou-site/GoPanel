package database

import (
	"strings"
	"testing"
)

// TestPgListUsersSQLColumns 回归：pg_roles 视图没有 usename 列
// （那是 pg_user / pg_stat_activity 的列名），混用会报
// `column "usename" does not exist`（SQLSTATE 42703），
// 表现为「数据库用户标签页查询用户失败」。
func TestPgListUsersSQLColumns(t *testing.T) {
	if !strings.Contains(pgListUsersSQL, `pg_roles`) {
		t.Fatal("查询应基于 pg_roles 系统视图")
	}
	for _, col := range []string{`rolname`, `rolsuper`, `rolcanlogin`} {
		if !strings.Contains(pgListUsersSQL, col) {
			t.Fatalf("查询缺少 pg_roles 列 %q：%s", col, pgListUsersSQL)
		}
	}
	for _, wrong := range []string{`usename`, `usesuper`} {
		if strings.Contains(pgListUsersSQL, wrong) {
			t.Fatalf("查询混入了 pg_user 的列 %q（pg_roles 不存在该列）：%s", wrong, pgListUsersSQL)
		}
	}
}
