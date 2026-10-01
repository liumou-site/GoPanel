// user.go 账号与授权仓储：DatabaseUser / DatabaseGrant。
package database

import (
	"errors"
	"time"

	dbmodel "cnb.cool/liumou.site/GoPanel/internal/model/database"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// UserRepo 数据库账号数据访问。
type UserRepo struct{}

// NewUser 创建账号仓储。
func NewUser() *UserRepo { return &UserRepo{} }

// Create 新增账号，回填主键。
func (r *UserRepo) Create(m *dbmodel.DatabaseUser) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = uint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 按四元组 upsert 账号（创建或更新密码/描述）。
func (r *UserRepo) Save(m *dbmodel.DatabaseUser) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = uint(time.Now().Unix())
	existing, err := r.GetBy(dbTypeOf(m), m.Database, m.Username, m.Host)
	if err == nil {
		m.Id = existing.Id
		m.Created = existing.Created
	}
	if m.Id == 0 {
		m.Id = 0
		m.Created = uint(time.Now().Unix())
		return dbx.Create(m).Error
	}
	return dbx.Save(m).Error
}

// GetBy 按类型 + 实例 + 用户名 + 主机取账号。
func (r *UserRepo) GetBy(dbType, database, username, host string) (*dbmodel.DatabaseUser, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseUser{}
	if err := dbx.Where(`type = ? AND database = ? AND username = ? AND host = ?`,
		dbType, database, username, host).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 按类型 + 实例列出账号。
func (r *UserRepo) List(dbType, database, keyword string) ([]*dbmodel.DatabaseUser, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	db := dbx.Model(&dbmodel.DatabaseUser{}).Where(`type = ? AND database = ?`, dbType, database)
	if keyword != `` {
		db = db.Where(`username LIKE ? OR host LIKE ?`, `%`+keyword+`%`, `%`+keyword+`%`)
	}
	rows := []*dbmodel.DatabaseUser{}
	if err := db.Order(`username ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdatePassword 更新账号密码与描述。
func (r *UserRepo) UpdatePassword(id uint, password, description string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	up := map[string]interface{}{`password`: password, `updated`: uint(time.Now().Unix())}
	if description != `` {
		up[`description`] = description
	}
	return dbx.Model(&dbmodel.DatabaseUser{}).Where(`id = ?`, id).Updates(up).Error
}

// Delete 按主键删除账号（物理删除）。
func (r *UserRepo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&dbmodel.DatabaseUser{}).Error
}

// DeleteByDatabase 按实例名删除全部账号（删除实例时清理）。
func (r *UserRepo) DeleteByDatabase(dbType, database string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND database = ?`, dbType, database).
		Delete(&dbmodel.DatabaseUser{}).Error
}

// dbTypeOf 返回实体类型（未赋值时回退 mysql）。
func dbTypeOf(m *dbmodel.DatabaseUser) string {
	if m.Type == `` {
		return dbmodel.TypeMySQL
	}
	return m.Type
}

// GrantRepo 账号授权记录数据访问。
type GrantRepo struct{}

// NewGrant 创建授权仓储。
func NewGrant() *GrantRepo { return &GrantRepo{} }

// Create 新增授权记录。
func (r *GrantRepo) Create(m *dbmodel.DatabaseGrant) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = uint(time.Now().Unix())
	return dbx.Create(m).Error
}

// GetBy 按五元组取授权记录。
func (r *GrantRepo) GetBy(dbType, database, dbName, username, host string) (*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseGrant{}
	if err := dbx.Where(`type = ? AND database = ? AND db_name = ? AND username = ? AND host = ?`,
		dbType, database, dbName, username, host).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 按实例 + 库名列出授权记录。
func (r *GrantRepo) List(dbType, database, dbName string) ([]*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	db := dbx.Model(&dbmodel.DatabaseGrant{}).Where(`type = ? AND database = ?`, dbType, database)
	if dbName != `` {
		db = db.Where(`db_name = ?`, dbName)
	}
	rows := []*dbmodel.DatabaseGrant{}
	if err := db.Order(`db_name ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByUser 按实例 + 用户 + 主机列出授权记录。
func (r *GrantRepo) ListByUser(dbType, database, username, host string) ([]*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseGrant{}
	if err := dbx.Where(`type = ? AND database = ? AND username = ? AND host = ?`,
		dbType, database, username, host).Order(`db_name ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// Delete 按五元组删除授权记录。
func (r *GrantRepo) Delete(dbType, database, dbName, username, host string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND database = ? AND db_name = ? AND username = ? AND host = ?`,
		dbType, database, dbName, username, host).Delete(&dbmodel.DatabaseGrant{}).Error
}

// DeleteByDatabase 按实例名删除全部授权记录（删除实例时清理）。
func (r *GrantRepo) DeleteByDatabase(dbType, database string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND database = ?`, dbType, database).
		Delete(&dbmodel.DatabaseGrant{}).Error
}
