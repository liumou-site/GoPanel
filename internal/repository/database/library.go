// library.go 库记录仓储：MySQL/PostgreSQL 实例内的数据库记录。
package database

import (
	"errors"
	"strings"
	"time"

	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// MysqlRepo MySQL 库记录数据访问。
type MysqlRepo struct{}

// NewMysql 创建 MySQL 库记录仓储。
func NewMysql() *MysqlRepo { return &MysqlRepo{} }

// Create 新增 MySQL 库记录。
func (r *MysqlRepo) Create(m *dbmodel.DatabaseMysql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 全量更新 MySQL 库记录（按主键）。
func (r *MysqlRepo) Save(m *dbmodel.DatabaseMysql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按uuid删除 MySQL 库记录。
func (r *MysqlRepo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.DatabaseMysql{}).Error
}

// DeleteByInstance 按实例UUID删除全部库记录（删除实例时清理）。
func (r *MysqlRepo) DeleteByInstance(instanceUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`instance_uuid = ?`, instanceUuid).Delete(&dbmodel.DatabaseMysql{}).Error
}

// GetByInstance 按实例UUID + 库名取单条。
func (r *MysqlRepo) GetByInstance(instanceUuid, name string) (*dbmodel.DatabaseMysql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseMysql{}
	if err := dbx.Where(`instance_uuid = ? AND name = ?`, instanceUuid, name).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询 MySQL 库记录。
func (r *MysqlRepo) List(query *dbmodel.MysqlQueryRequest) ([]*dbmodel.DatabaseMysql, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := dbx.Model(&dbmodel.DatabaseMysql{})
	if query != nil {
		if strings.Compare(query.InstanceUuid, ``) != 0 {
			db = db.Where(`instance_uuid = ?`, query.InstanceUuid)
		}
		if strings.Compare(query.Keyword, ``) != 0 {
			db = db.Where(`name LIKE ?`, `%`+query.Keyword+`%`)
		}
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*dbmodel.DatabaseMysql{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListAll 按实例UUID列出全部 MySQL 库记录。
func (r *MysqlRepo) ListAll(instanceUuid string) ([]*dbmodel.DatabaseMysql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseMysql{}
	if err := dbx.Where(`instance_uuid = ?`, instanceUuid).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateDescription 按uuid更新库描述。
func (r *MysqlRepo) UpdateDescription(uuid, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMysql{}).
		Where(`uuid = ?`, uuid).Update(`description`, desc).Error
}

// PgRepo PostgreSQL 库记录数据访问。
type PgRepo struct{}

// NewPg 创建 PostgreSQL 库记录仓储。
func NewPg() *PgRepo { return &PgRepo{} }

// Create 新增 PostgreSQL 库记录。
func (r *PgRepo) Create(m *dbmodel.DatabasePostgresql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 全量更新 PostgreSQL 库记录（按主键）。
func (r *PgRepo) Save(m *dbmodel.DatabasePostgresql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按uuid删除 PostgreSQL 库记录。
func (r *PgRepo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.DatabasePostgresql{}).Error
}

// DeleteByInstance 按实例UUID删除全部库记录。
func (r *PgRepo) DeleteByInstance(instanceUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`instance_uuid = ?`, instanceUuid).Delete(&dbmodel.DatabasePostgresql{}).Error
}

// GetByInstance 按实例UUID + 库名取单条。
func (r *PgRepo) GetByInstance(instanceUuid, name string) (*dbmodel.DatabasePostgresql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabasePostgresql{}
	if err := dbx.Where(`instance_uuid = ? AND name = ?`, instanceUuid, name).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询 PostgreSQL 库记录。
func (r *PgRepo) List(query *dbmodel.PgQueryRequest) ([]*dbmodel.DatabasePostgresql, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := dbx.Model(&dbmodel.DatabasePostgresql{})
	if query != nil {
		if strings.Compare(query.InstanceUuid, ``) != 0 {
			db = db.Where(`instance_uuid = ?`, query.InstanceUuid)
		}
		if strings.Compare(query.Keyword, ``) != 0 {
			db = db.Where(`name LIKE ?`, `%`+query.Keyword+`%`)
		}
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*dbmodel.DatabasePostgresql{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListAll 按实例UUID列出全部 PostgreSQL 库记录。
func (r *PgRepo) ListAll(instanceUuid string) ([]*dbmodel.DatabasePostgresql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabasePostgresql{}
	if err := dbx.Where(`instance_uuid = ?`, instanceUuid).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateDescription 按uuid更新库描述。
func (r *PgRepo) UpdateDescription(uuid, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabasePostgresql{}).
		Where(`uuid = ?`, uuid).Update(`description`, desc).Error
}
