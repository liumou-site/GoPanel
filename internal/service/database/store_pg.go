// store_pg.go 商店应用安装的 PostgreSQL 联动：幂等建库建账号并登记面板记录。
//
// 与 store_mysql.go 同构：全部语句幂等，重复安装 / 重新配置可安全重跑。
// PG 没有 CREATE DATABASE / CREATE USER 的 IF NOT EXISTS 形态，
// 存在性经 pg_database / pg_roles 系统表查询判定（远程直连与本地容器 psql 均可）。
package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// QueryScalar 执行查询并返回首行首列值（远程模式走参数化查询，本地容器模式
// 走 psql -tA 输出即标量值）；无结果行返回空串。
func (e *pgExec) QueryScalar(query string) (string, error) {
	if e.db != nil {
		rows, err := e.QueryRows(query)
		if err != nil {
			return ``, err
		}
		if len(rows) == 0 || len(rows[0]) == 0 {
			return ``, nil
		}
		return rows[0][0], nil
	}
	timeout := e.timeout
	if timeout == 0 {
		timeout = 30
	}
	cmd := []string{`psql`, `-U`, `postgres`, `-tA`, `-c`, query}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	out, code, err := execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: []string{`PGPASSWORD=` + e.password}})
	if err != nil {
		return ``, err
	}
	if code != 0 {
		return ``, errors.New(strings.TrimSpace(out))
	}
	return strings.TrimSpace(out), nil
}

// StorePostgresqlEnsure 商店应用关联创建 PostgreSQL 数据库与账号（幂等）：
// 库不存在则创建，账号不存在则创建、已存在则同步密码，并授予该库全部权限；
// 最后登记面板记录。
// StorePostgresqlEnsure 返回登记后的库 / 账号记录 UUID（卸载时按此精准删除）。
func (s *Service) StorePostgresqlEnsure(instance *database.Database, dbName, username, password string) (string, string, error) {
	if instance == nil {
		return ``, ``, ErrNotFound
	}
	if strings.Compare(database.NormalizeType(instance.Type), database.TypePostgresql) != 0 {
		return ``, ``, ErrUnsupportedType
	}
	if strings.Compare(dbName, ``) == 0 || strings.Compare(username, ``) == 0 || strings.Compare(password, ``) == 0 {
		return ``, ``, ErrPasswordEmpty
	}
	executor, err := pgExecFrom(instance)
	if err != nil {
		return ``, ``, err
	}
	if err := executor.EnsureStoreDatabase(dbName); err != nil {
		return ``, ``, err
	}
	if err := executor.EnsureStoreUser(username, password, dbName); err != nil {
		return ``, ``, err
	}
	return s.recordStorePostgresql(instance, dbName, username, password)
}

// EnsureStoreDatabase 幂等创建库（先查 pg_database 判存在，标识符经转义防注入）。
func (e *pgExec) EnsureStoreDatabase(name string) error {
	exists, err := e.QueryScalar(fmt.Sprintf(
		`SELECT 1 FROM pg_database WHERE datname = %s`, sqlLiteral(name)))
	if err != nil {
		return err
	}
	if strings.Compare(exists, `1`) == 0 {
		return nil
	}
	return e.CreateDatabase(name)
}

// EnsureStoreUser 幂等创建/同步账号并授予指定库全部权限：
// 账号不存在时创建，已存在（如重新配置时改了随机密码）时把密码同步为本次提交值。
func (e *pgExec) EnsureStoreUser(username, password, dbName string) error {
	exists, err := e.QueryScalar(fmt.Sprintf(
		`SELECT 1 FROM pg_roles WHERE rolname = %s`, sqlLiteral(username)))
	if err != nil {
		return err
	}
	if strings.Compare(exists, `1`) != 0 {
		if err := e.ExecSQL(fmt.Sprintf("CREATE USER %s WITH PASSWORD %s",
			pgIdent(username), sqlLiteral(password)), e.timeout); err != nil {
			return err
		}
	} else if err := e.ChangePassword(username, password); err != nil {
		return err
	}
	if err := e.ExecSQL(fmt.Sprintf("GRANT ALL PRIVILEGES ON DATABASE %s TO %s",
		pgIdent(dbName), pgIdent(username)), e.timeout); err != nil {
		return err
	}
	// PostgreSQL 15 起 public schema 默认不再向普通角色开放 CREATE，
	// 仅 GRANT 数据库权限不足以让应用建表。把库属主设为应用账号，
	// 使 pg_database_owner 角色对 public schema 的授权随之生效。
	return e.ExecSQL(fmt.Sprintf("ALTER DATABASE %s OWNER TO %s",
		pgIdent(dbName), pgIdent(username)), e.timeout)
}

// recordStorePostgresql 登记 / 更新库、账号与授权的面板记录（描述标记来源，便于辨认），
// 返回库 / 账号记录 UUID。
func (s *Service) recordStorePostgresql(instance *database.Database, dbName, username, password string) (string, string, error) {
	const desc = `商店应用关联创建`
	enc, err := encryptValue(password)
	if err != nil {
		return ``, ``, err
	}
	// 账号记录：幂等 upsert，取回账号 uuid（PG 账号无主机维度，固定 localhost）
	userUuid, err := s.ensureUserRecord(&database.EnsureUserParams{
		Type: instance.Type, InstanceUuid: instance.Uuid,
		Username: username, Host: `localhost`, PasswordEnc: enc, Description: desc,
	})
	if err != nil {
		return ``, ``, err
	}
	// 库记录：不存在则创建，已存在则同步账号与密码
	record, err := s.pg.GetByInstance(instance.Uuid, dbName)
	if err != nil {
		if !errors.Is(err, berrors.ErrNotFound) {
			return ``, ``, err
		}
		record = &database.DatabasePostgresql{
			Name: dbName, From: instance.From, InstanceUuid: instance.Uuid,
			Format: `UTF8`, UserUuid: userUuid, Password: enc, Description: desc,
		}
		if err := s.pg.Create(record); err != nil {
			return ``, ``, err
		}
	} else {
		record.UserUuid = userUuid
		record.Password = enc
		if err := s.pg.Save(record); err != nil {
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
