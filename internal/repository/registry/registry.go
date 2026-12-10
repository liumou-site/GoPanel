// Package registry Docker 镜像仓库仓储。
//
// DB 经 store.GetDB 获取；认证 / 定时检测仍取全量，管理列表走分页查询。
package registry

import (
	"errors"
	"strings"
	"time"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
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

// UpdateCheckStatus 按主键写入访问 / 登录两路检测结果。
func (r *Repo) UpdateCheckStatus(p *registrydata.UpdateCheckStatusParams) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&registrydata.Registry{}).Where(`id = ?`, p.Id).Updates(map[string]interface{}{
		`network_status`:  p.NetworkStatus,
		`network_message`: p.NetworkMessage,
		`auth_status`:     p.AuthStatus,
		`auth_message`:    p.AuthMessage,
		`updated`:         util.ToUint(time.Now().Unix()),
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

// ListPage 分页查询仓库（id 升序）；page/size 非法时退化为全量返回。
func (r *Repo) ListPage(query *registrydata.QueryRequest, page, size int) ([]*registrydata.Registry, *util.Page, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	rows := []*registrydata.Registry{}
	p, err := util.Paginate(buildRegistryQuery(dbx, query),
		&pagination.Params{Page: page, Size: size, Order: `id`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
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
	if strings.Compare(query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, query.Name)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR url LIKE ?`, like, like)
	}
	return tx
}
