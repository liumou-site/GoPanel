// user.go 账号与授权仓储：DatabaseUser / DatabaseGrant。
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
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Save 按自然键（type+instance+username+host）upsert 账号（创建或更新密码/描述）。
func (r *UserRepo) Save(m *dbmodel.DatabaseUser) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	existing, err := r.GetBy(dbTypeOf(m), m.InstanceUuid, m.Username, m.Host)
	if err == nil {
		m.Id = existing.Id
		m.Uuid = existing.Uuid
		m.Created = existing.Created
	}
	if m.Id == 0 {
		m.Id = 0
		m.Created = util.ToUint(time.Now().Unix())
		return dbx.Create(m).Error
	}
	return dbx.Save(m).Error
}

// GetBy 按类型 + 实例 + 用户名 + 主机取账号。
func (r *UserRepo) GetBy(dbType, instanceUuid, username, host string) (*dbmodel.DatabaseUser, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseUser{}
	if err := dbx.Where(`type = ? AND instance_uuid = ? AND username = ? AND host = ?`,
		dbType, instanceUuid, username, host).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetByUuid 按全局标识取账号。
func (r *UserRepo) GetByUuid(uuid string) (*dbmodel.DatabaseUser, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseUser{}
	if err := dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 按类型 + 实例列出账号。
func (r *UserRepo) List(dbType, instanceUuid, keyword string) ([]*dbmodel.DatabaseUser, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	db := dbx.Model(&dbmodel.DatabaseUser{}).Where(`type = ? AND instance_uuid = ?`, dbType, instanceUuid)
	if strings.Compare(keyword, ``) != 0 {
		db = db.Where(`username LIKE ? OR host LIKE ?`, `%`+keyword+`%`, `%`+keyword+`%`)
	}
	rows := []*dbmodel.DatabaseUser{}
	if err := db.Order(`username ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdatePassword 按uuid更新账号密码与描述。
func (r *UserRepo) UpdatePassword(uuid, password, description string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	up := map[string]interface{}{`password`: password, `updated`: util.ToUint(time.Now().Unix())}
	if strings.Compare(description, ``) != 0 {
		up[`description`] = description
	}
	return dbx.Model(&dbmodel.DatabaseUser{}).Where(`uuid = ?`, uuid).Updates(up).Error
}

// Delete 按uuid删除账号（物理删除）。
func (r *UserRepo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.DatabaseUser{}).Error
}

// DeleteByInstance 按实例UUID删除全部账号（删除实例时清理）。
func (r *UserRepo) DeleteByInstance(dbType, instanceUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND instance_uuid = ?`, dbType, instanceUuid).
		Delete(&dbmodel.DatabaseUser{}).Error
}

// dbTypeOf 返回实体类型（未赋值时回退 mysql）。
func dbTypeOf(m *dbmodel.DatabaseUser) string {
	if strings.Compare(m.Type, ``) == 0 {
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
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// GetBy 按实例 + 库 + 用户取授权记录。
func (r *GrantRepo) GetBy(dbType, instanceUuid, dbName, userUuid string) (*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseGrant{}
	if err := dbx.Where(`type = ? AND instance_uuid = ? AND db_name = ? AND user_uuid = ?`,
		dbType, instanceUuid, dbName, userUuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 按实例 + 库名列出授权记录。
func (r *GrantRepo) List(dbType, instanceUuid, dbName string) ([]*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	db := dbx.Model(&dbmodel.DatabaseGrant{}).Where(`type = ? AND instance_uuid = ?`, dbType, instanceUuid)
	if strings.Compare(dbName, ``) != 0 {
		db = db.Where(`db_name = ?`, dbName)
	}
	rows := []*dbmodel.DatabaseGrant{}
	if err := db.Order(`db_name ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByUser 按实例 + 用户列出授权记录。
func (r *GrantRepo) ListByUser(dbType, instanceUuid, userUuid string) ([]*dbmodel.DatabaseGrant, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseGrant{}
	if err := dbx.Where(`type = ? AND instance_uuid = ? AND user_uuid = ?`,
		dbType, instanceUuid, userUuid).Order(`db_name ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// Delete 按实例 + 库 + 用户删除授权记录。
func (r *GrantRepo) Delete(dbType, instanceUuid, dbName, userUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND instance_uuid = ? AND db_name = ? AND user_uuid = ?`,
		dbType, instanceUuid, dbName, userUuid).Delete(&dbmodel.DatabaseGrant{}).Error
}

// DeleteByInstance 按实例UUID删除全部授权记录（删除实例时清理）。
func (r *GrantRepo) DeleteByInstance(dbType, instanceUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND instance_uuid = ?`, dbType, instanceUuid).
		Delete(&dbmodel.DatabaseGrant{}).Error
}

// DeleteByUser 按实例UUID + 用户UUID删除该用户全部授权（删除账号时清理）。
func (r *GrantRepo) DeleteByUser(dbType, instanceUuid, userUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND instance_uuid = ? AND user_uuid = ?`,
		dbType, instanceUuid, userUuid).Delete(&dbmodel.DatabaseGrant{}).Error
}

// DeleteByOne 删除单条授权（实例 + 库 + 用户 UUID）。
func (r *GrantRepo) DeleteByOne(dbType, instanceUuid, dbName, userUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`type = ? AND instance_uuid = ? AND db_name = ? AND user_uuid = ?`,
		dbType, instanceUuid, dbName, userUuid).Delete(&dbmodel.DatabaseGrant{}).Error
}
