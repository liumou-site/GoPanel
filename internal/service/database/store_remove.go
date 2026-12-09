// store_remove.go 商店应用卸载的数据库联动：按安装时登记的 UUID 精准删除
// 关联的库与专属账号。
//
// 与手动删库（DeleteMysqlDB / DeletePgDB）的差异：应用已卸载、库已专用，
// 不做「仍有授权 / 仍有绑定」的关联检查，且只删安装时登记的那一条库与账号
// 记录（按 UUID 定位），绝不动同实例上其他库的授权。
package database

import (
	"errors"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// StoreDatabaseRemove 删除商店应用关联的库与专属账号（幂等：库 / 账号已被
// 手工删除时按成功处理）。instance 为关联实例记录，dbUuid / userUuid 为
// 安装时登记的库 / 账号记录 UUID（Redis 关联不建库，调用方不传入）。
func (s *Service) StoreDatabaseRemove(instance *database.Database, dbUuid, dbName, userUuid string) error {
	if instance == nil {
		return ErrNotFound
	}
	switch database.NormalizeType(instance.Type) {
	case database.TypeRedis:
		return nil // Redis 关联只确认连通，不建库，无需删除
	case database.TypePostgresql:
		return s.storeRemovePostgresql(instance, dbUuid, dbName, userUuid)
	default: // mysql / mariadb
		return s.storeRemoveMySQL(instance, dbUuid, dbName, userUuid)
	}
}

// storeRemoveMySQL MySQL / MariaDB：DROP DATABASE IF EXISTS → 删库记录 → 删账号（连带授权）。
func (s *Service) storeRemoveMySQL(instance *database.Database, dbUuid, dbName, userUuid string) error {
	executor, err := mysqlExecFrom(instance)
	if err != nil {
		return err
	}
	// IF EXISTS：库已被手工删除时按成功处理
	if err := executor.DropDatabase(dbName); err != nil {
		return err
	}
	if strings.Compare(dbUuid, ``) != 0 {
		if err := s.mysql.Delete(dbUuid); err != nil {
			return err
		}
	}
	// 账号可能已被手工删除（GetByUuid NotFound）：容忍并跳过
	if strings.Compare(userUuid, ``) != 0 {
		if _, uerr := s.user.GetByUuid(userUuid); uerr == nil {
			if err := s.DeleteMysqlUser(&database.MysqlUserDelete{UserUuid: userUuid}); err != nil {
				return err
			}
		} else if !errors.Is(uerr, berrors.ErrNotFound) {
			return uerr
		}
	}
	return nil
}

// storeRemovePostgresql PostgreSQL：终止连接并 DROP → 删库记录 → 删账号（连带授权）。
func (s *Service) storeRemovePostgresql(instance *database.Database, dbUuid, dbName, userUuid string) error {
	executor, err := pgExecFrom(instance)
	if err != nil {
		return err
	}
	if err := executor.DropDatabase(dbName); err != nil {
		return err
	}
	if strings.Compare(dbUuid, ``) != 0 {
		if err := s.pg.Delete(dbUuid); err != nil {
			return err
		}
	}
	if strings.Compare(userUuid, ``) != 0 {
		if _, uerr := s.user.GetByUuid(userUuid); uerr == nil {
			if err := s.DeletePgUser(&database.PostgresqlUserDelete{UserUuid: userUuid}); err != nil {
				return err
			}
		} else if !errors.Is(uerr, berrors.ErrNotFound) {
			return uerr
		}
	}
	return nil
}
