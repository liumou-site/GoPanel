// store_mysql.go 商店应用安装的数据库联动：按 ID 取实例与幂等建库建账号。
//
// 商店应用在 app.toml 声明 [database] 后，安装时面板在用户选定的实例上
// 创建数据库与专属账号（全部语句幂等，重复安装/重新配置可安全重跑），
// 并同步登记面板内的库 / 账号 / 授权记录，便于在「数据库管理」界面查看。
package database

import (
	"errors"
	"fmt"

	database "cnb.cool/liumou.site/GoPanel/internal/model/database"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
)

// GetByID 按主键取实例。
func (s *Service) GetByID(id uint) (*database.Database, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Id: id})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

// StoreMySQLEnsure 商店应用关联创建数据库与账号（幂等）：
// 库不存在则创建（utf8mb4 / utf8mb4_general_ci），账号不存在则创建、
// 已存在则同步密码，并授予该库全部权限；最后登记面板记录。
func (s *Service) StoreMySQLEnsure(instance *database.Database, dbName, username, password string) error {
	if instance == nil {
		return ErrNotFound
	}
	if database.NormalizeType(instance.Type) != database.TypeMySQL {
		return ErrUnsupportedType
	}
	if dbName == `` || username == `` || password == `` {
		return ErrPasswordEmpty
	}
	executor, err := mysqlExecFrom(instance)
	if err != nil {
		return err
	}
	if err := executor.EnsureStoreDatabase(dbName); err != nil {
		return err
	}
	if err := executor.EnsureStoreUser(username, password, dbName); err != nil {
		return err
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

// recordStoreMySQL 登记 / 更新库、账号与授权的面板记录（描述标记来源，便于辨认）。
func (s *Service) recordStoreMySQL(instance *database.Database, dbName, username, password string) error {
	const desc = `商店应用关联创建`
	enc, err := encryptValue(password)
	if err != nil {
		return err
	}
	// 库记录：不存在则创建，已存在则同步账号与密码
	record, err := s.mysql.GetByName(instance.Name, dbName)
	if err != nil {
		if !errors.Is(err, berrors.ErrNotFound) {
			return err
		}
		record = &database.DatabaseMysql{
			Name: dbName, From: instance.From, MysqlName: instance.Name,
			Format: `utf8mb4`, Collation: `utf8mb4_general_ci`,
			Username: username, Permission: `%`, Description: desc,
			Password: enc,
		}
		if err := s.mysql.Create(record); err != nil {
			return err
		}
	} else {
		record.Username = username
		record.Password = enc
		if err := s.mysql.Save(record); err != nil {
			return err
		}
	}
	// 账号记录：不存在则补建，已存在则同步密码
	if meta, err := s.user.GetBy(instance.Type, instance.Name, username, `%`); err == nil {
		if err := s.user.UpdatePassword(meta.Id, enc, ``); err != nil {
			return err
		}
	} else if errors.Is(err, berrors.ErrNotFound) {
		if err := saveMysqlUserCreds(instance.Type, instance.Name, username, `%`, password, desc); err != nil {
			return err
		}
	} else {
		return err
	}
	// 授权记录：缺失时补登
	if _, err := s.grant.GetBy(instance.Type, instance.Name, dbName, username, `%`); err != nil {
		if !errors.Is(err, berrors.ErrNotFound) {
			return err
		}
		grant := &database.DatabaseGrant{
			Type: instance.Type, Database: instance.Name, DBName: dbName,
			Username: username, Host: `%`,
		}
		if err := s.grant.Create(grant); err != nil {
			return err
		}
	}
	return nil
}
