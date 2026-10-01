// library_mongo.go MongoDB 实例内的数据库记录仓储。
package database

import (
	"errors"
	"time"

	dbmodel "cnb.cool/liumou.site/GoPanel/internal/model/database"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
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
	m.Created = uint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Delete 按主键删除 MongoDB 库记录。
func (r *MongoRepo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&dbmodel.DatabaseMongodb{}).Error
}

// DeleteByNames 按实例名删除全部库记录。
func (r *MongoRepo) DeleteByNames(mongoName string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`mongodb_name = ?`, mongoName).Delete(&dbmodel.DatabaseMongodb{}).Error
}

// GetByName 按实例名 + 库名取单条。
func (r *MongoRepo) GetByName(mongoName, name string) (*dbmodel.DatabaseMongodb, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DatabaseMongodb{}
	if err := dbx.Where(`mongodb_name = ? AND name = ?`, mongoName, name).First(m).Error; err != nil {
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
		if query.Database != `` {
			db = db.Where(`mongodb_name = ?`, query.Database)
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
	rows := []*dbmodel.DatabaseMongodb{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListAll 按实例名列出全部 MongoDB 库记录。
func (r *MongoRepo) ListAll(mongoName string) ([]*dbmodel.DatabaseMongodb, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dbmodel.DatabaseMongodb{}
	if err := dbx.Where(`mongodb_name = ?`, mongoName).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateDescription 更新库描述。
// UpdateAccount 更新库记录的绑定账号（用户名与加密后的密码）。
func (r *MongoRepo) UpdateAccount(id uint, username, password string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMongodb{}).
		Where(`id = ?`, id).
		Updates(map[string]interface{}{`username`: username, `password`: password}).Error
}

func (r *MongoRepo) UpdateDescription(id uint, desc string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&dbmodel.DatabaseMongodb{}).
		Where(`id = ?`, id).Update(`description`, desc).Error
}
