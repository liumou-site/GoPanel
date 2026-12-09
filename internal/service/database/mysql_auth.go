// mysql_auth.go MySQL/MariaDB 账号与授权管理（客户端实现）。
// 运行状态 / 运行参数 / 字符集选项见 mysql_status_param.go。
package database

import (
	"errors"
	"fmt"
	"strings"
)

// CreateUser 创建用户并授权（支持多主机；密码字面量经转义防注入）。
func (e *mysqlExec) CreateUser(username, password, permission, database string) error {
	for _, ident := range userIdentities(username, permission) {
		if err := e.ExecSQL(fmt.Sprintf("CREATE USER %s IDENTIFIED BY %s", ident, sqlLiteral(password)), e.timeout); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), `error 1396`) {
				return errors.New(`用户已存在`)
			}
			return err
		}
		grant := fmt.Sprintf("GRANT ALL PRIVILEGES ON %s TO %s", dbScope(database), ident)
		if e.isMySQL57() {
			grant += fmt.Sprintf(" IDENTIFIED BY %s", sqlLiteral(password))
		}
		grant += " WITH GRANT OPTION"
		if err := e.ExecSQL(grant, e.timeout); err != nil {
			return err
		}
	}
	return nil
}

// CreateUserOnly 仅创建用户（不授权；密码字面量经转义防注入）。
func (e *mysqlExec) CreateUserOnly(username, host, password string) error {
	if err := e.ExecSQL(fmt.Sprintf("CREATE USER %s IDENTIFIED BY %s",
		userIdentity(username, host), sqlLiteral(password)), e.timeout); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), `error 1396`) {
			return errors.New(`用户已存在`)
		}
		return err
	}
	return nil
}

// GrantUser 授权用户访问指定库。
func (e *mysqlExec) GrantUser(database, username, host string) error {
	sqlText := fmt.Sprintf("GRANT ALL PRIVILEGES ON %s TO %s WITH GRANT OPTION",
		dbScope(database), userIdentity(username, host))
	return e.ExecSQL(sqlText, e.timeout)
}

// RevokeGrant 回收用户对指定库的授权。
func (e *mysqlExec) RevokeGrant(database, username, host string) error {
	if err := e.ExecSQL(fmt.Sprintf("REVOKE ALL PRIVILEGES ON %s FROM %s",
		dbScope(database), userIdentity(username, host)), e.timeout); err != nil {
		return err
	}
	_ = e.ExecSQL(fmt.Sprintf("REVOKE GRANT OPTION ON %s FROM %s",
		dbScope(database), userIdentity(username, host)), e.timeout)
	return nil
}

// DropUser 删除用户。
func (e *mysqlExec) DropUser(username, host string) error {
	sqlText := fmt.Sprintf("DROP USER IF EXISTS %s", userIdentity(username, host))
	if strings.HasPrefix(e.version, `5.6`) {
		sqlText = fmt.Sprintf("DROP USER %s", userIdentity(username, host))
	}
	return e.ExecSQL(sqlText, e.timeout)
}

// RenameUser 修改用户主机。
func (e *mysqlExec) RenameUser(username, host, newHost string) error {
	if strings.Compare(host, newHost) == 0 {
		return nil
	}
	return e.ExecSQL(fmt.Sprintf("RENAME USER %s TO %s",
		userIdentity(username, host), userIdentity(username, newHost)), e.timeout)
}

// ChangePassword 修改用户密码（密码字面量经转义防注入）。
func (e *mysqlExec) ChangePassword(username, host, password string) error {
	sqlText := fmt.Sprintf("ALTER USER %s IDENTIFIED BY %s", userIdentity(username, host), sqlLiteral(password))
	if e.isMySQL57() {
		sqlText = fmt.Sprintf("SET PASSWORD FOR %s = PASSWORD(%s)", userIdentity(username, host), sqlLiteral(password))
	}
	return e.ExecSQL(sqlText, e.timeout)
}

// isMySQL57 判断是否为 5.6/5.7 版本（影响密码/授权语法）。
func (e *mysqlExec) isMySQL57() bool {
	return strings.HasPrefix(e.version, `5.6`) || strings.HasPrefix(e.version, `5.7`)
}

// ListUsers 列出全部账号（user@host）。
func (e *mysqlExec) ListUsers() ([]MysqlUserItem, error) {
	rows, err := e.QueryRows(`SELECT user, host FROM mysql.user ORDER BY user, host`)
	if err != nil {
		return nil, err
	}
	items := make([]MysqlUserItem, 0)
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		if IsMysqlSystemUser(r[0]) {
			continue
		}
		items = append(items, MysqlUserItem{Username: r[0], Host: r[1]})
	}
	return items, nil
}

// ListGrants 列出全部业务库授权（排除系统库与 root）。
func (e *mysqlExec) ListGrants() ([]MysqlGrantItem, error) {
	rows, err := e.QueryRows(
		`SELECT db, user, host FROM mysql.db WHERE db NOT IN ('information_schema','mysql','performance_schema','sys','__recycle_bin__','recycle_bin') ORDER BY db, user, host`)
	if err != nil {
		return nil, err
	}
	items := make([]MysqlGrantItem, 0)
	for _, r := range rows {
		if len(r) < 3 {
			continue
		}
		if strings.Compare(r[1], `root`) == 0 {
			continue
		}
		items = append(items, MysqlGrantItem{Database: r[0], Username: r[1], Host: r[2]})
	}
	return items, nil
}
