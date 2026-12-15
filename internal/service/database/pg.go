// pg.go PostgreSQL 客户端：统一远程（pgx 直连）与本地（容器 exec psql）操作。
//
// 参考 1Panel agent/utils/postgresql/client{remote,local}.go：
// 建库/删库（含占用检查）/同步、建用户/删用户/改密、超级用户权限变更。
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// pgExec PostgreSQL 命令执行器。
type pgExec struct {
	db        *sql.DB // 远程模式连接（nil 时走容器）
	container string  // 本地容器名
	endpoint  string  // 容器所属引擎端点
	password  string  // 容器内 postgres 密码
	timeout   uint    // 超时（秒）
}

// ExecSQL 执行一条 SQL（远程直连 / 容器内 psql）。
func (e *pgExec) ExecSQL(sqlText string, timeout uint) error {
	if e.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
		defer cancel()
		if _, err := e.db.ExecContext(ctx, sqlText); err != nil {
			return err
		}
		return nil
	}
	cmd := []string{`psql`, `-U`, `postgres`, `-c`, sqlText}
	ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
	defer cancel()
	out, code, err := execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: []string{`PGPASSWORD=` + e.password}})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}

// QueryRows 执行查询并返回行数据（远程直连 / 容器内 psql 批处理）。
//
// 本地容器实例没有 SQL 连接句柄，改为在容器内以无表头、无对齐模式执行同一条
// SQL（psql -A -t），再用制表符分隔的文本还原成单元格矩阵——这样监控、库同步
// 等读取类逻辑在 local 与 remote 实例上共用同一套实现。
func (e *pgExec) QueryRows(query string, args ...interface{}) ([][]string, error) {
	if e.db == nil {
		return e.queryContainer(query, args)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([][]string, 0)
	vals := make([]interface{}, len(cols))
	ptrs := make([]interface{}, len(cols))
	for rows.Next() {
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			if v == nil {
				row[i] = ``
			} else {
				row[i] = fmt.Sprintf(`%v`, v)
			}
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// queryContainer 容器内执行查询（仅支持无参 SQL，结果按批处理文本解析）。
func (e *pgExec) queryContainer(query string, args []interface{}) ([][]string, error) {
	if len(args) > 0 {
		return nil, errors.New(`本地容器模式不支持带参数的查询`)
	}
	timeout := e.timeout
	if timeout == 0 {
		timeout = 30
	}
	// 字段分隔符传真实制表符：exec 是 argv 直传（不经 shell），无需转义。
	cmd := []string{`psql`, `-U`, `postgres`, `-A`, `-t`, `-F`, "\t", `-c`, query}
	ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
	defer cancel()
	out, code, err := execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: []string{`PGPASSWORD=` + e.password}})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, errors.New(strings.TrimSpace(out))
	}
	return parseTabRows(stripClientNotice(out)), nil
}

// Close 释放远程连接（容器模式无连接可释放）。
func (e *pgExec) Close() {
	if e.db != nil {
		_ = e.db.Close()
	}
}

// CreateDatabase 创建数据库（标识符经转义防注入）。
func (e *pgExec) CreateDatabase(name string) error {
	err := e.ExecSQL(fmt.Sprintf("CREATE DATABASE %s", pgIdent(name)), e.timeout)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), `already exists`) {
		return errors.New(`数据库已存在`)
	}
	return err
}

// DropDatabase 删除数据库（存在活动连接时需先终止）。
func (e *pgExec) DropDatabase(name string) error {
	if err := e.terminateConnections(name); err != nil {
		return err
	}
	err := e.ExecSQL(fmt.Sprintf("DROP DATABASE %s", pgIdent(name)), e.timeout)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), `being accessed`) {
		return errors.New(`数据库存在活动连接，删除失败`)
	}
	return err
}

// terminateConnections 终止目标库的活动连接（仅 PostgreSQL 9.2+；字面量经转义防注入）。
func (e *pgExec) terminateConnections(name string) error {
	sqlText := fmt.Sprintf(
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = %s AND pid <> pg_backend_pid()`,
		sqlLiteral(name))
	_, err := e.QueryRows(sqlText)
	return err
}

// SyncDatabases 列出实例内全部业务库。
func (e *pgExec) SyncDatabases() ([]string, error) {
	rows, err := e.QueryRows(
		`SELECT datname FROM pg_database WHERE datistemplate = false AND datname <> 'postgres' ORDER BY datname`)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		if len(r) > 0 {
			names = append(names, r[0])
		}
	}
	return names, nil
}

// CreateUser 创建用户并授权数据库（标识符与密码字面量均经转义防注入）。
func (e *pgExec) CreateUser(username, password, database string, superUser bool) error {
	sqlText := fmt.Sprintf("CREATE USER %s WITH PASSWORD %s", pgIdent(username), sqlLiteral(password))
	if err := e.ExecSQL(sqlText, e.timeout); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), `already exists`) {
			return errors.New(`用户已存在`)
		}
		return err
	}
	if superUser {
		if err := e.ChangePrivileges(username, true); err != nil {
			return err
		}
	}
	if strings.Compare(database, ``) != 0 {
		return e.ExecSQL(fmt.Sprintf("GRANT ALL PRIVILEGES ON DATABASE %s TO %s",
			pgIdent(database), pgIdent(username)), e.timeout)
	}
	return nil
}

// CreateUserOnly 仅创建用户（不授权；密码字面量经转义防注入）。
func (e *pgExec) CreateUserOnly(username, password string) error {
	if err := e.ExecSQL(fmt.Sprintf("CREATE USER %s WITH PASSWORD %s",
		pgIdent(username), sqlLiteral(password)), e.timeout); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), `already exists`) {
			return errors.New(`用户已存在`)
		}
		return err
	}
	return nil
}

// DropUser 删除用户（标识符经转义防注入）。
func (e *pgExec) DropUser(username string) error {
	return e.ExecSQL(fmt.Sprintf("DROP USER IF EXISTS %s", pgIdent(username)), e.timeout)
}

// ChangePassword 修改用户密码（标识符与密码字面量均经转义防注入）。
func (e *pgExec) ChangePassword(username, password string) error {
	return e.ExecSQL(fmt.Sprintf("ALTER USER %s WITH PASSWORD %s",
		pgIdent(username), sqlLiteral(password)), e.timeout)
}

// ChangePrivileges 变更超级用户权限（标识符经转义防注入）。
func (e *pgExec) ChangePrivileges(username string, superUser bool) error {
	role := `NOLOGIN`
	if superUser {
		role = `SUPERUSER`
	}
	return e.ExecSQL(fmt.Sprintf("ALTER ROLE %s WITH %s", pgIdent(username), role), e.timeout)
}

// pgListUsersSQL 列出可登录业务用户。
//
// 注意列名口径：pg_roles 里是 rolname / rolsuper / rolcanlogin；
// usename 只存在于 pg_user / pg_stat_activity——混用会报
// `column "usename" does not exist`（SQLSTATE 42703）。
const pgListUsersSQL = `SELECT rolname, rolsuper FROM pg_roles
WHERE rolcanlogin = true AND rolname <> 'postgres' ORDER BY rolname`

// ListUsers 列出实例内全部业务用户。
func (e *pgExec) ListUsers() ([]PgUserItem, error) {
	rows, err := e.QueryRows(pgListUsersSQL)
	if err != nil {
		return nil, err
	}
	items := make([]PgUserItem, 0, len(rows))
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		items = append(items, PgUserItem{Username: r[0], SuperUser: strings.Compare(r[1], `t`) == 0})
	}
	return items, nil
}

// PgUserItem 实例内账号信息。
type PgUserItem struct {
	Username  string // 账号名
	SuperUser bool   // 是否为超级用户
}
