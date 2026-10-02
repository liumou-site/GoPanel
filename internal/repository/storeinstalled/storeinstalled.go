// Package storeinstalled 已安装应用仓储。
//
// 迁移自 backend/repository/store_installed_repository.go：
// DB 经 store.GetDB 获取，UPSERT/查询条件与旧行为一致。
package storeinstalled

import (
	"errors"
	"strings"
	"time"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// Repo 已安装应用数据访问。
type Repo struct{}

// New 创建安装记录仓储。
func New() *Repo { return &Repo{} }

// Upsert 按应用标识幂等写入安装记录。
func (r *Repo) Upsert(m *storedata.Installed) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = uint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: `ident`}},
		DoUpdates: clause.AssignmentColumns([]string{`app_name`, `version`, `repo_key`, `work_dir`,
			`env_file`, `vars`, `status`, `logs`, `installed_by`, `installed_at`, `updated`}),
	}).Create(m).Error
}

// UpdateStatus 仅更新安装状态与日志。
func (r *Repo) UpdateStatus(id uint, status, logs string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.Installed{}).Where(`id = ?`, id).
		Updates(map[string]interface{}{`status`: status, `logs`: logs, `updated`: uint(time.Now().Unix())}).Error
}

// Delete 按 ID 删除安装记录。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&storedata.Installed{}, id).Error
}

// DeleteUninstalled 清理历史遗留的「已卸载」状态记录（旧版本卸载只改状态不删
// 记录，记录会一直留在已安装列表；新版本卸载直接删记录）。返回清理条数。
func (r *Repo) DeleteUninstalled() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	tx := dbx.Where(`status = ?`, `uninstalled`).Delete(&storedata.Installed{})
	return tx.RowsAffected, tx.Error
}

// GetBy 按查询条件取单条安装记录；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *storedata.InstalledQueryRequest) (*storedata.Installed, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &storedata.Installed{}
	if err := buildStoreInstalledQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询已安装应用。
func (r *Repo) List(query *storedata.InstalledQueryRequest) ([]*storedata.Installed, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildStoreInstalledQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []*storedata.Installed{}
	if err := db.Order(`installed_at DESC, id DESC`).Offset((query.Page - 1) * query.Size).
		Limit(query.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *storedata.InstalledQueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildStoreInstalledQuery(dbx, query).Count(&total).Error
	return total, err
}

// ListIdents 返回全部已安装应用的标识集合。
func (r *Repo) ListIdents() (map[string]bool, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.Installed{}
	if err := dbx.Model(&storedata.Installed{}).
		Select(`ident`).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.Ident] = true
	}
	return out, nil
}

// ListVersionMap 返回全部已安装应用的标识 → 版本映射（供「可升级」判定）。
func (r *Repo) ListVersionMap() (map[string]string, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.Installed{}
	if err := dbx.Model(&storedata.Installed{}).
		Select(`ident`, `version`).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Ident] = row.Version
	}
	return out, nil
}

// buildStoreInstalledQuery 构建安装记录查询条件。
func buildStoreInstalledQuery(db *gorm.DB, query *storedata.InstalledQueryRequest) *gorm.DB {
	tx := db.Model(&storedata.Installed{})
	if query == nil {
		return tx
	}
	if query.ID != nil {
		tx = tx.Where(`id = ?`, *query.ID)
	}
	if query.Ident != nil && *query.Ident != `` {
		tx = tx.Where(`ident = ?`, *query.Ident)
	}
	if kw := strings.TrimSpace(query.Keyword); kw != `` {
		like := `%` + kw + `%`
		tx = tx.Where(`ident LIKE ? OR app_name LIKE ?`, like, like)
	}
	return tx
}

// UpdateRepoKey 把某仓库键下的安装记录迁移到新仓库键（唯一 KEY 上线后的历史数据迁移；
// 新旧键一致或无匹配行时为幂等空操作）。
func (r *Repo) UpdateRepoKey(oldKey, newKey string) error {
	if oldKey == `` || oldKey == newKey {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.Installed{}).Where(`repo_key = ?`, oldKey).
		Update(`repo_key`, newKey).Error
}
