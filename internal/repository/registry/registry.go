// Package registry Docker 镜像仓库仓储。
//
// DB 经 store.GetDB 获取；仓库条目量级小，List 不做分页。
package registry

import (
	"errors"
	"time"

	registrydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/registry"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// Repo 镜像仓库数据访问。
type Repo struct{}

// New 创建镜像仓库仓储。
func New() *Repo { return &Repo{} }

// Create 新增仓库。
func (r *Repo) Create(m *registrydata.Registry) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 全量更新仓库。
func (r *Repo) Update(m *registrydata.Registry) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// UpdateStatus 按主键写入最近检测结果（状态与说明）。
func (r *Repo) UpdateStatus(id uint, status, message string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&registrydata.Registry{}).Where(`id = ?`, id).Updates(map[string]interface{}{
		`status`:  status,
		`message`: message,
		`updated`: util.ToUint(time.Now().Unix()),
	}).Error
}

// Delete 按主键删除仓库。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&registrydata.Registry{}, id).Error
}

// GetBy 按查询条件取单条仓库；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *registrydata.QueryRequest) (*registrydata.Registry, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &registrydata.Registry{}
	if err := buildRegistryQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 按查询条件列出全部仓库（id 升序）。
func (r *Repo) List(query *registrydata.QueryRequest) ([]*registrydata.Registry, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*registrydata.Registry{}
	err = buildRegistryQuery(dbx, query).Order(`id ASC`).Find(&rows).Error
	return rows, err
}

// buildRegistryQuery 构造仓库查询条件。
func buildRegistryQuery(db *gorm.DB, query *registrydata.QueryRequest) *gorm.DB {
	tx := db.Model(&registrydata.Registry{})
	if query == nil {
		return tx
	}
	if query.Id != 0 {
		tx = tx.Where(`id = ?`, query.Id)
	}
	if query.Name != `` {
		tx = tx.Where(`name = ?`, query.Name)
	}
	if query.Keyword != `` {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR url LIKE ?`, like, like)
	}
	return tx
}
