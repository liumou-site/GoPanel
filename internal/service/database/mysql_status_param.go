// mysql_status_param.go MySQL 运行状态、运行参数与字符集选项加载（客户端实现）。
package database

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// LoadStatus 加载关键运行状态（SHOW GLOBAL STATUS）。
func (e *mysqlExec) LoadStatus() (map[string]string, error) {
	rows, err := e.QueryRows(`SHOW GLOBAL STATUS`)
	if err != nil {
		return nil, err
	}
	status := make(map[string]string, len(rows))
	for _, r := range rows {
		if len(r) == 2 {
			status[r[0]] = r[1]
		}
	}
	return status, nil
}

// LoadVariables 加载运行参数（SHOW GLOBAL VARIABLES）。
func (e *mysqlExec) LoadVariables() (map[string]string, error) {
	rows, err := e.QueryRows(`SHOW GLOBAL VARIABLES`)
	if err != nil {
		return nil, err
	}
	vars := make(map[string]string, len(rows))
	for _, r := range rows {
		if len(r) == 2 {
			vars[r[0]] = r[1]
		}
	}
	return vars, nil
}

// UpdateVariables 批量更新运行参数（SET GLOBAL）。
func (e *mysqlExec) UpdateVariables(items []MysqlVariableItem) error {
	for _, item := range items {
		if !validMysqlVariable(item.Param) {
			continue
		}
		sqlText := fmt.Sprintf("SET GLOBAL %s = '%s'", item.Param, item.Value)
		if err := e.ExecSQL(sqlText, e.timeout); err != nil {
			return err
		}
	}
	return nil
}

// validMysqlVariable 允许修改的变量白名单。
func validMysqlVariable(name string) bool {
	switch strings.ToLower(name) {
	case `max_connections`, `wait_timeout`, `sort_buffer_size`, `join_buffer_size`,
		`read_buffer_size`, `thread_cache_size`, `tmp_table_size`, `key_buffer_size`,
		`innodb_buffer_pool_size`, `slow_query_log`, `long_query_time`:
		return true
	default:
		return false
	}
}

// LoadFormatCollation 加载字符集与排序规则选项。
func (e *mysqlExec) LoadFormatCollation() ([]FormatCollationOption, error) {
	rows, err := e.QueryRows(
		`SELECT CHARACTER_SET_NAME, COLLATION_NAME FROM INFORMATION_SCHEMA.COLLATIONS ORDER BY CHARACTER_SET_NAME, COLLATION_NAME`)
	if err != nil {
		return nil, err
	}
	formatMap := map[string][]string{}
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		formatMap[r[0]] = append(formatMap[r[0]], r[1])
	}
	options := make([]FormatCollationOption, 0, len(formatMap))
	for format, collations := range formatMap {
		options = append(options, FormatCollationOption{Format: format, Collations: collations})
	}
	sort.Slice(options, func(i, j int) bool { return options[i].Format < options[j].Format })
	return options, nil
}

// ChangeAccessParams 修改远程访问权限的参数。
type ChangeAccessParams struct {
	Username      string // 用户名（root 时强制任意主机并沿用实例密码）
	Password      string // 用户密码
	OldPermission string // 原主机集合
	NewPermission string // 新主机集合
	Database      string // 数据库名（* 表示全部）
}

// ChangeAccess 修改远程访问权限（主机集合变更：删除旧主机账号 + 重建新主机账号）。
func (e *mysqlExec) ChangeAccess(p ChangeAccessParams) error {
	username, password := p.Username, p.Password
	oldPermission, newPermission, database := p.OldPermission, p.NewPermission, p.Database
	if username == `root` {
		oldPermission = `%`
		database = `*`
		password = e.password
	}
	if newPermission != oldPermission {
		if err := e.DropUserByPermission(username, oldPermission); err != nil {
			return err
		}
		if username == `root` {
			return nil
		}
	}
	if err := e.CreateUser(username, password, newPermission, database); err != nil {
		return err
	}
	return e.ExecSQL(`FLUSH PRIVILEGES`, 300)
}

// DropUserByPermission 按主机集合删除用户。
func (e *mysqlExec) DropUserByPermission(username, permission string) error {
	for _, ident := range userIdentities(username, permission) {
		sqlText := fmt.Sprintf("DROP USER IF EXISTS %s", ident)
		if err := e.ExecSQL(sqlText, e.timeout); err != nil {
			return err
		}
	}
	return nil
}

// MysqlUserItem 实例内账号信息。
type MysqlUserItem struct {
	Username string // 账号名
	Host     string // 来源主机
}

// MysqlGrantItem 实例内授权信息。
type MysqlGrantItem struct {
	Database string // 授权的数据库
	Username string // 账号名
	Host     string // 来源主机
}

// MysqlVariableItem 参数键值。
type MysqlVariableItem struct {
	Param string // 参数名
	Value string // 参数值
}

// stripMysqlWarnings 去除 mysql 客户端常见告警行。
var stripMysqlWarnings = regexp.MustCompile(`(?m)^mysql: \[Warning\].*$\n?`)

// cleanMysqlOutput 清理容器模式输出中的告警与空行。
func cleanMysqlOutput(out string) string {
	out = stripMysqlWarnings.ReplaceAllString(out, ``)
	return strings.TrimSpace(out)
}
