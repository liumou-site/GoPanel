// Package database 数据库管理域数据仓储。
//
// 实体见 internal/model/database：实例（Database）、库记录
// （DatabaseMysql/DatabasePostgresql/DatabaseMongodb）、账号（DatabaseUser）、
// 授权（DatabaseGrant）。DB 经 store.GetDB 获取，条件查询走 Query 结构体。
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

// Repo 数据库实例数据访问。
type Repo struct{}

// New 创建实例仓储。
func New() *Repo { return &Repo{} }

// Create 新增实例，回填主键。
func (r *Repo) Create(m *dbmodel.Database) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新实例。
func (r *Repo) Update(m *dbmodel.Database) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按uuid删除实例。
func (r *Repo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.Database{}).Error
}

// GetBy 按查询条件取单条实例；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *dbmodel.QueryRequest) (*dbmodel.Database, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.Database{}
	if err := buildDatabaseQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetByUuid 按实例UUID取单条。
func (r *Repo) GetByUuid(uuid string) (*dbmodel.Database, error) {
	return r.GetBy(&dbmodel.QueryRequest{Uuid: uuid})
}

// GetByName 按实例名称取单条。
func (r *Repo) GetByName(name string) (*dbmodel.Database, error) {
	return r.GetBy(&dbmodel.QueryRequest{Name: name})
}

// List 分页查询实例。
func (r *Repo) List(query *dbmodel.QueryRequest) ([]*dbmodel.Database, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildDatabaseQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*dbmodel.Database{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Count 统计数据库实例数量（query 为空时全量）。
func (r *Repo) Count(query *dbmodel.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildDatabaseQuery(dbx, query).Count(&total).Error
	return total, err
}

// ListAll 按类型列出全部实例（下拉选项用）。
func (r *Repo) ListAll(dbType string) ([]*dbmodel.Database, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	db := dbx.Model(&dbmodel.Database{})
	if strings.Compare(dbType, ``) != 0 {
		db = db.Where(`type = ?`, dbType)
	}
	rows := []*dbmodel.Database{}
	if err := db.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// buildDatabaseQuery 构造实例查询条件。
func buildDatabaseQuery(db *gorm.DB, query *dbmodel.QueryRequest) *gorm.DB {
	tx := db.Model(&dbmodel.Database{})
	if query == nil {
		return tx
	}
	if query.Id != 0 {
		tx = tx.Where(`id = ?`, query.Id)
	}
	if strings.Compare(query.Uuid, ``) != 0 {
		tx = tx.Where(`uuid = ?`, query.Uuid)
	}
	if strings.Compare(query.Type, ``) != 0 {
		tx = tx.Where(`type = ?`, query.Type)
	}
	if strings.Compare(query.From, ``) != 0 {
		tx = tx.Where(`from = ?`, query.From)
	}
	if strings.Compare(query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, query.Name)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR address LIKE ?`, like, like)
	}
	return tx
}
