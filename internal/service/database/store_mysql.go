// store_mysql.go 商店应用安装的数据库联动：按 ID 取实例与幂等建库建账号。
//
// 商店应用在 app.toml 声明 [database] 后，安装时面板在用户选定的实例上
// 创建数据库与专属账号（全部语句幂等，重复安装/重新配置可安全重跑），
// 并同步登记面板内的库 / 账号 / 授权记录，便于在「数据库管理」界面查看。
package database

import (
	"errors"
	"fmt"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// StoreMySQLEnsure 商店应用关联创建数据库与账号（幂等）：
// 库不存在则创建（utf8mb4 / utf8mb4_general_ci），账号不存在则创建、
// 已存在则同步密码，并授予该库全部权限；最后登记面板记录。
// 返回登记后的库 / 账号记录 UUID（卸载时按此精准删除）。
func (s *Service) StoreMySQLEnsure(instance *database.Database, dbName, username, password string) (string, string, error) {
	if instance == nil {
		return ``, ``, ErrNotFound
	}
	if strings.Compare(database.NormalizeType(instance.Type), database.TypeMySQL) != 0 {
		return ``, ``, ErrUnsupportedType
	}
	if strings.Compare(dbName, ``) == 0 || strings.Compare(username, ``) == 0 || strings.Compare(password, ``) == 0 {
		return ``, ``, ErrPasswordEmpty
	}
	executor, err := mysqlExecFrom(instance)
	if err != nil {
		return ``, ``, err
	}
	if err := executor.EnsureStoreDatabase(dbName); err != nil {
		return ``, ``, err
	}
	if err := executor.EnsureStoreUser(username, password, dbName); err != nil {
		return ``, ``, err
	}
	return s.recordStoreMySQL(instance, dbName, username, password)
}

// EnsureStoreDatabase 幂等创建库（固定 utf8mb4 + utf8mb4_general_ci，标识符经转义防注入）。
func (e *mysqlExec) EnsureStoreDatabase(name string) error {
	sqlText := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci", mysqlIdent(name))
	return e.ExecSQL(sqlText, e.timeout)
}

// EnsureStoreUser 幂等创建/同步账号并授予指定库全部权限。
// 新版本（MySQL 8+ / MariaDB 10.2+）用 CREATE USER IF NOT EXISTS + ALTER USER 同步密码；
// 5.6/5.7 老方言直接 GRANT ... IDENTIFIED BY（账号缺失时自动创建并设置密码）。
func (e *mysqlExec) EnsureStoreUser(username, password, dbName string) error {
	ident := userIdentity(username, `%`)
	if e.isMySQL57() {
		sqlText := fmt.Sprintf("GRANT ALL PRIVILEGES ON %s TO %s IDENTIFIED BY %s",
			dbScope(dbName), ident, sqlLiteral(password))
		return e.ExecSQL(sqlText, e.timeout)
	}
	if err := e.ExecSQL(fmt.Sprintf("CREATE USER IF NOT EXISTS %s IDENTIFIED BY %s",
		ident, sqlLiteral(password)), e.timeout); err != nil {
		return err
	}
	// 账号已存在（如重新配置时改了随机密码）时把密码同步为本次提交值
	if err := e.ExecSQL(fmt.Sprintf("ALTER USER %s IDENTIFIED BY %s",
		ident, sqlLiteral(password)), e.timeout); err != nil {
		return err
	}
	return e.ExecSQL(fmt.Sprintf("GRANT ALL PRIVILEGES ON %s TO %s",
		dbScope(dbName), ident), e.timeout)
}

// recordStoreMySQL 登记 / 更新库、账号与授权的面板记录（描述标记来源，便于辨认），
// 返回库 / 账号记录 UUID。
func (s *Service) recordStoreMySQL(instance *database.Database, dbName, username, password string) (string, string, error) {
	const desc = `商店应用关联创建`
	enc, err := encryptValue(password)
	if err != nil {
		return ``, ``, err
	}
	// 账号记录：幂等 upsert，取回账号 uuid
	userUuid, err := s.ensureUserRecord(&database.EnsureUserParams{
		Type: instance.Type, InstanceUuid: instance.Uuid,
		Username: username, Host: `%`, PasswordEnc: enc, Description: desc,
	})
	if err != nil {
		return ``, ``, err
	}
	// 库记录：不存在则创建，已存在则同步账号与密码
	record, err := s.mysql.GetByInstance(instance.Uuid, dbName)
	if err != nil {
		if !errors.Is(err, berrors.ErrNotFound) {
			return ``, ``, err
		}
		record = &database.DatabaseMysql{
			Name: dbName, From: instance.From, InstanceUuid: instance.Uuid,
			Format: `utf8mb4`, Collation: `utf8mb4_general_ci`,
			UserUuid: userUuid, Permission: `%`, Description: desc, Password: enc,
		}
		if err := s.mysql.Create(record); err != nil {
			return ``, ``, err
		}
	} else {
		record.UserUuid = userUuid
		record.Password = enc
		if err := s.mysql.Save(record); err != nil {
			return ``, ``, err
		}
	}
	// 授权记录：缺失时补登（按 uuid 关联）
	if _, err := s.grant.GetBy(instance.Type, instance.Uuid, dbName, userUuid); err != nil {
		if !errors.Is(err, berrors.ErrNotFound) {
			return ``, ``, err
		}
		grant := &database.DatabaseGrant{
			Type: instance.Type, InstanceUuid: instance.Uuid, DBName: dbName, UserUuid: userUuid,
		}
		if err := s.grant.Create(grant); err != nil {
			return ``, ``, err
		}
	}
	return record.Uuid, userUuid, nil
}

// ensureUserRecord 幂等 upsert 账号记录并返回账号 uuid。
func (s *Service) ensureUserRecord(p *database.EnsureUserParams) (string, error) {
	u := &database.DatabaseUser{
		Type: p.Type, InstanceUuid: p.InstanceUuid, Username: p.Username,
		Host: p.Host, Password: p.PasswordEnc, Description: p.Description,
	}
	if err := s.user.Save(u); err != nil {
		return ``, err
	}
	saved, err := s.user.GetBy(p.Type, p.InstanceUuid, p.Username, p.Host)
	if err != nil {
		return ``, err
	}
	return saved.Uuid, nil
}
