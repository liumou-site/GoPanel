// mysql.go MySQL/MariaDB 客户端：统一远程（SQL 驱动直连）与本地（容器 exec）操作。
//
// 参考 1Panel agent/utils/mysql/client{remote,local,user_sql}.go：
// 建库/删库/同步、建用户/删用户/改密/改主机、授权/回收、状态/变量/字符集。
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

// MySQL 系统账号（不允许面板操作）。
var mysqlSystemUsers = map[string]bool{
	`root`: true, `mysql.session`: true, `mysql.sys`: true,
	`mysql.infoschema`: true, `mysqlxsys`: true, `mariadb.sys`: true,
	`debian-sys-maint`: true, `healthcheck`: true,
}

// IsMysqlSystemUser 判断是否 MySQL 系统账号。
func IsMysqlSystemUser(username string) bool {
	return mysqlSystemUsers[strings.ToLower(username)]
}

// mysqlExec 远程/本地 MySQL 命令执行器。
type mysqlExec struct {
	db        *sql.DB // 远程模式连接（nil 时走容器）
	container string  // 本地容器名
	endpoint  string  // 容器所属引擎端点（同名容器跨引擎时精确路由）
	password  string  // 容器内 root 密码（本地模式）
	version   string  // 版本（影响 SQL 方言）
	timeout   uint    // 超时（秒）
}

// ExecSQL 执行一条 SQL（远程直连 / 容器内 mysql 客户端）。
func (e *mysqlExec) ExecSQL(sqlText string, timeout uint) error {
	if e.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
		defer cancel()
		if _, err := e.db.ExecContext(ctx, sqlText); err != nil {
			return err
		}
		return nil
	}
	cmd := []string{`mysql`, `-uroot`, `-e`, sqlText}
	ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
	defer cancel()
	out, code, err := execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: []string{`MYSQL_PWD=` + e.password}})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}

// QueryRows 执行查询并返回行数据（远程直连 / 容器内 mysql 批处理）。
//
// 本地容器实例没有 SQL 连接句柄，改为在容器内以批处理模式执行同一条 SQL
// （-N 去掉表头、-B 制表符分隔），再把纯文本结果还原成单元格矩阵。这样监控、
// 库同步等读取类逻辑在 local 与 remote 实例上共用同一套实现，不再区分来源。
func (e *mysqlExec) QueryRows(query string, args ...interface{}) ([][]string, error) {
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
func (e *mysqlExec) queryContainer(query string, args []interface{}) ([][]string, error) {
	if len(args) > 0 {
		return nil, errors.New(`本地容器模式不支持带参数的查询`)
	}
	timeout := e.timeout
	if timeout == 0 {
		timeout = 30
	}
	cmd := []string{`mysql`, `-uroot`, `-N`, `-B`, `-e`, query}
	ctx, cancel := context.WithTimeout(context.Background(), util.DurationSeconds(timeout))
	defer cancel()
	out, code, err := execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: []string{`MYSQL_PWD=` + e.password}})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, errors.New(strings.TrimSpace(out))
	}
	return parseTabRows(out), nil
}

// Close 释放远程连接（容器模式无连接可释放）。
func (e *mysqlExec) Close() {
	if e.db != nil {
		_ = e.db.Close()
	}
}

// splitHosts 拆分主机列表（逗号分隔，去空），空则回退 %。
func splitHosts(permission string) []string {
	parts := strings.Split(permission, `,`)
	res := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.Compare(p, ``) == 0 || seen[p] {
			continue
		}
		seen[p] = true
		res = append(res, p)
	}
	if len(res) == 0 {
		return []string{`%`}
	}
	return res
}

// firstHost 取主机列表的首个主机（空则回退 %）。
func firstHost(permission string) string {
	return splitHosts(permission)[0]
}

// userIdentity 生成 'user'@'host' 标识（转义单引号）。
func userIdentity(username, host string) string {
	u := strings.ReplaceAll(username, `'`, `''`)
	h := strings.ReplaceAll(host, `'`, `''`)
	return fmt.Sprintf(`'%s'@'%s'`, u, h)
}

// userIdentities 生成全部主机对应的用户标识。
func userIdentities(username, permission string) []string {
	hosts := splitHosts(permission)
	users := make([]string, 0, len(hosts))
	for _, h := range hosts {
		users = append(users, userIdentity(username, h))
	}
	return users
}

// dbScope 生成库作用域（* → *.*，否则 `db`.*；标识符经转义防注入）。
func dbScope(database string) string {
	if strings.Compare(database, `*`) == 0 {
		return `*.*`
	}
	return mysqlIdent(database) + `.*`
}

// CreateDatabase 创建数据库（字符集 + 排序规则；标识符经转义防注入）。
// 排序规则取值由 LoadFormatCollation 从服务端读回，非法字符集 / 排序规则在此拦截。
func (e *mysqlExec) CreateDatabase(name, format, collation string) error {
	if !validCharset(format) {
		return errors.New(`非法的字符集`)
	}
	if strings.Compare(collation, ``) != 0 && !validCollation(collation) {
		return errors.New(`非法的排序规则`)
	}
	sqlText := fmt.Sprintf("CREATE DATABASE %s DEFAULT CHARACTER SET %s", mysqlIdent(name), format)
	if strings.Compare(collation, ``) != 0 {
		sqlText += fmt.Sprintf(" COLLATE %s", collation)
	}
	err := e.ExecSQL(sqlText, e.timeout)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), `error 1007`) {
		return errors.New(`数据库已存在`)
	}
	return err
}

// DropDatabase 删除数据库（标识符经转义防注入）。
func (e *mysqlExec) DropDatabase(name string) error {
	return e.ExecSQL(fmt.Sprintf("DROP DATABASE IF EXISTS %s", mysqlIdent(name)), e.timeout)
}

// SyncDatabases 列出实例内全部业务库（字符集/排序规则）。
func (e *mysqlExec) SyncDatabases() ([]MysqlDBItem, error) {
	rows, err := e.QueryRows(
		`SELECT schema_name, default_character_set_name, default_collation_name FROM information_schema.SCHEMATA`)
	if err != nil {
		return nil, err
	}
	items := make([]MysqlDBItem, 0)
	for _, r := range rows {
		if len(r) < 3 {
			continue
		}
		if mysqlSkipDB(r[0]) {
			continue
		}
		items = append(items, MysqlDBItem{
			Name:      r[0],
			Format:    r[1],
			Collation: r[2],
		})
	}
	return items, nil
}

// mysqlSkipDB 系统库过滤。
func mysqlSkipDB(name string) bool {
	switch name {
	case `information_schema`, `mysql`, `performance_schema`, `sys`,
		`__recycle_bin__`, `recycle_bin`:
		return true
	default:
		return false
	}
}

// FormatCollationOption 字符集/排序规则选项。
type FormatCollationOption struct {
	Format     string   `json:"format"`     // 字符集名称
	Collations []string `json:"collations"` // 该字符集支持的排序规则
}

// MysqlDBItem 实例内数据库信息。
type MysqlDBItem struct {
	Name      string // 库名
	Format    string // 默认字符集
	Collation string // 默认排序规则
}
