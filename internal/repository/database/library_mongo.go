// library_mongo.go MongoDB 实例内的数据库记录仓储。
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

// MongoRepo MongoDB 库记录数据访问。
type MongoRepo struct{}

// NewMongo 创建 MongoDB 库记录仓储。
func NewMongo() *MongoRepo { return &MongoRepo{} }

// Create 新增 MongoDB 库记录。
func (r *MongoRepo) Create(m *dbmodel.DatabaseMongodb) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Delete 按uuid删除 MongoDB 库记录。
func (r *MongoRepo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.DatabaseMongodb{}).Error
}

// DeleteByInstance 按实例UUID删除全部库记录。
func (r *MongoRepo) DeleteByInstance(instanceUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`instance_uuid = ?`, instanceUuid).Delete(&dbmodel.DatabaseMongodb{}).Error
}

// GetByInstance 按实例UUID + 库名取单条。
func (r *MongoRepo) GetByInstance(instanceUuid, name string) (*dbmodel.DatabaseMongodb, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseMongodb{}
	if err := dbx.Where(`instance_uuid = ? AND name = ?`, instanceUuid, name).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询 MongoDB 库记录。
func (r *MongoRepo) List(query *dbmodel.MongoQueryRequest) ([]*dbmodel.DatabaseMongodb, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := dbx.Model(&dbmodel.DatabaseMongodb{})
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
	rows := []*dbmodel.DatabaseMongodb{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListAll 按实例UUID列出全部 MongoDB 库记录。
func (r *MongoRepo) ListAll(instanceUuid string) ([]*dbmodel.DatabaseMongodb, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseMongodb{}
	if err := dbx.Where(`instance_uuid = ?`, instanceUuid).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateAccount 按uuid更新库记录的绑定账号（账号UUID与加密后的密码）。
func (r *MongoRepo) UpdateAccount(uuid, userUuid, password string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMongodb{}).
		Where(`uuid = ?`, uuid).
		Updates(map[string]interface{}{`user_uuid`: userUuid, `password`: password}).Error
}

// UpdateDescription 按uuid更新库描述。
func (r *MongoRepo) UpdateDescription(uuid, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMongodb{}).
		Where(`uuid = ?`, uuid).Update(`description`, desc).Error
}
