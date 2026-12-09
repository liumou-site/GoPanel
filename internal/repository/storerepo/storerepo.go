// Package storerepo 商店仓库源仓储。
//
// 迁移自 backend/repository/store_repo_repository.go：
// DB 经 store.GetDB 获取，查询条件与旧行为一致。
package storerepo

import (
	"errors"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 商店仓库源数据访问。
type Repo struct{}

// New 创建仓库源仓储。
func New() *Repo { return &Repo{} }

// Create 新增仓库源。
func (r *Repo) Create(m *storedata.Repo) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新仓库源。
func (r *Repo) Update(m *storedata.Repo) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// UpdateSyncState 更新同步状态（成功清空错误、失败记录原因）。
func (r *Repo) UpdateSyncState(id uint, count int, syncErr string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	updates := map[string]interface{}{
		`last_sync_at`:    util.ToUint(time.Now().Unix()),
		`last_sync_error`: syncErr,
		`updated`:         util.ToUint(time.Now().Unix()),
	}
	if strings.Compare(syncErr, ``) == 0 {
		updates[`app_count`] = count
	}
	return dbx.Model(&storedata.Repo{}).Where(`id = ?`, id).Updates(updates).Error
}

// Delete 按 ID 删除仓库源。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&storedata.Repo{}, id).Error
}

// GetBy 按查询条件取单条仓库源；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *storedata.RepoQueryRequest) (*storedata.Repo, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &storedata.Repo{}
	if err := buildStoreRepoQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *storedata.RepoQueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildStoreRepoQuery(dbx, query).Count(&total).Error
	return total, err
}

// List 分页查询仓库源（按优先级、ID 升序）。
func (r *Repo) List(query *storedata.RepoQueryRequest) ([]*storedata.Repo, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildStoreRepoQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []*storedata.Repo{}
	if err := db.Order(`priority ASC, id ASC`).Offset((query.Page - 1) * query.Size).
		Limit(query.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListEnabled 查询全部启用的仓库源（同步与商店聚合使用）。
func (r *Repo) ListEnabled() ([]*storedata.Repo, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	enabled := `1`
	rows := []*storedata.Repo{}
	err = buildStoreRepoQuery(dbx, &storedata.RepoQueryRequest{Enabled: &enabled}).
		Order(`priority ASC, id ASC`).Find(&rows).Error
	return rows, err
}

// buildStoreRepoQuery 构建仓库源查询条件。
func buildStoreRepoQuery(db *gorm.DB, query *storedata.RepoQueryRequest) *gorm.DB {
	tx := db.Model(&storedata.Repo{})
	if query == nil {
		return tx
	}
	if query.ID != nil {
		tx = tx.Where(`id = ?`, *query.ID)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, *query.Name)
	}
	if query.Key != nil && strings.Compare(*query.Key, ``) != 0 {
		// key 为 MySQL 保留字，用 map 条件让 gorm 负责列名转义
		tx = tx.Where(map[string]interface{}{`key`: *query.Key})
	}
	if query.Enabled != nil && strings.Compare(*query.Enabled, ``) != 0 {
		tx = tx.Where(`enabled = ?`, *query.Enabled)
	}
	if keyword := strings.TrimSpace(query.LikeName); strings.Compare(keyword, ``) != 0 {
		like := `%` + keyword + `%`
		tx = tx.Where(`name LIKE ? OR url LIKE ? OR description LIKE ?`, like, like, like)
	}
	return tx
}
