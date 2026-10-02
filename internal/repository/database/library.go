// library.go 库记录仓储：MySQL/PostgreSQL 实例内的数据库记录。
package database

import (
	"errors"
	"time"

	dbmodel "cnb.cool/liumou.site/GoPanel/internal/model/database"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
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
	m.Created = uint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 全量更新 MySQL 库记录（按主键）。
func (r *MysqlRepo) Save(m *dbmodel.DatabaseMysql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = uint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按主键删除 MySQL 库记录。
func (r *MysqlRepo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&dbmodel.DatabaseMysql{}).Error
}

// DeleteByNames 按实例名删除全部库记录（删除实例时清理）。
func (r *MysqlRepo) DeleteByNames(mysqlName string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`mysql_name = ?`, mysqlName).Delete(&dbmodel.DatabaseMysql{}).Error
}

// GetByName 按实例名 + 库名取单条。
func (r *MysqlRepo) GetByName(mysqlName, name string) (*dbmodel.DatabaseMysql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseMysql{}
	if err := dbx.Where(`mysql_name = ? AND name = ?`, mysqlName, name).First(m).Error; err != nil {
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
		if query.Database != `` {
			db = db.Where(`mysql_name = ?`, query.Database)
		}
		if query.Keyword != `` {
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

// ListAll 按实例名列出全部 MySQL 库记录。
func (r *MysqlRepo) ListAll(mysqlName string) ([]*dbmodel.DatabaseMysql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseMysql{}
	if err := dbx.Where(`mysql_name = ?`, mysqlName).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateDescription 更新库描述。
func (r *MysqlRepo) UpdateDescription(id uint, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMysql{}).
		Where(`id = ?`, id).Update(`description`, desc).Error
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
	m.Created = uint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 全量更新 PostgreSQL 库记录（按主键）。
func (r *PgRepo) Save(m *dbmodel.DatabasePostgresql) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = uint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按主键删除 PostgreSQL 库记录。
func (r *PgRepo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&dbmodel.DatabasePostgresql{}).Error
}

// DeleteByNames 按实例名删除全部库记录。
func (r *PgRepo) DeleteByNames(pgName string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`postgresql_name = ?`, pgName).Delete(&dbmodel.DatabasePostgresql{}).Error
}

// GetByName 按实例名 + 库名取单条。
func (r *PgRepo) GetByName(pgName, name string) (*dbmodel.DatabasePostgresql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabasePostgresql{}
	if err := dbx.Where(`postgresql_name = ? AND name = ?`, pgName, name).First(m).Error; err != nil {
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
		if query.Database != `` {
			db = db.Where(`postgresql_name = ?`, query.Database)
		}
		if query.Keyword != `` {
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

// ListAll 按实例名列出全部 PostgreSQL 库记录。
func (r *PgRepo) ListAll(pgName string) ([]*dbmodel.DatabasePostgresql, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabasePostgresql{}
	if err := dbx.Where(`postgresql_name = ?`, pgName).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateDescription 更新库描述。
func (r *PgRepo) UpdateDescription(id uint, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabasePostgresql{}).
		Where(`id = ?`, id).Update(`description`, desc).Error
}
