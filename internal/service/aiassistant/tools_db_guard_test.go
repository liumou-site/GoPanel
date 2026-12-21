package aiassistant

import (
	"strings"
	"testing"
)

// TestSanitizeSQLRejectsWritableCTE 校验「只读 SQL」守卫：WITH 前缀的
// 数据修改语句（SQLite / MySQL / PostgreSQL 均合法且会真实执行）必须被拒绝，
// 否则 AI 数据库工具可以删改面板数据。
func TestSanitizeSQLRejectsWritableCTE(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		ok   bool
	}{
		{name: `WITH DELETE`, sql: `WITH x AS (SELECT 1) DELETE FROM gopanel_user`, ok: false},
		{name: `WITH UPDATE`, sql: `WITH x AS (SELECT 1) UPDATE gopanel_user SET disabled='Y'`, ok: false},
		{name: `WITH INSERT`, sql: `WITH x AS (SELECT 1) INSERT INTO gopanel_user(username) VALUES('x')`, ok: false},
		{name: `WITH REPLACE`, sql: `WITH x AS (SELECT 1) REPLACE INTO gopanel_kv(key,value) VALUES('a','b')`, ok: false},
		{name: `WITH ATTACH`, sql: `WITH x AS (SELECT 1) SELECT 1; ATTACH DATABASE '/tmp/x.db' AS y`, ok: false},
		{name: `WITH PRAGMA`, sql: `WITH x AS (SELECT 1) SELECT 1 FROM pragma_table_info('gopanel_user')`, ok: false},
		{name: `普通 SELECT`, sql: `SELECT id, name FROM upstream_node LIMIT 10`, ok: true},
		{name: `敏感表`, sql: `SELECT id, username FROM gopanel_user LIMIT 10`, ok: false},
		{name: `EXPLAIN ANALYZE`, sql: `EXPLAIN ANALYZE SELECT * FROM upstream_node`, ok: false},
		{name: `WITH + SELECT`, sql: `WITH x AS (SELECT 1 AS a) SELECT a FROM x`, ok: true},
		{name: `EXPLAIN`, sql: `EXPLAIN SELECT * FROM upstream_node`, ok: true},
		{name: `注释夹带`, sql: `WITH x AS (SELECT 1) /* c */ DELETE FROM gopanel_user`, ok: false},
		{name: `大写混合`, sql: `with x as (select 1) Delete from gopanel_user`, ok: false},
		{name: `破坏性写入`, sql: `DROP TABLE gopanel_user`, ok: false},
		{name: `多语句`, sql: `SELECT 1; DELETE FROM gopanel_user`, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := sanitizeSQL(tc.sql)
			if tc.ok && err != nil {
				t.Fatalf(`应放行，实际被拒绝: %v`, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf(`应拒绝，实际放行: %s`, tc.sql)
			}
			if !tc.ok && err != nil && tc.name == `WITH DELETE` &&
				!strings.Contains(err.Error(), `只读`) {
				t.Fatalf(`拒绝原因应点明只读约束，实际: %v`, err)
			}
		})
	}
}
