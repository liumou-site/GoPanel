// Package storeinstalled 已安装应用仓储。
//
// 迁移自 backend/repository/store_installed_repository.go：
// DB 经 store.GetDB 获取，UPSERT/查询条件与旧行为一致。
package storeinstalled

import (
	"errors"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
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
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: `ident`}},
		DoUpdates: clause.AssignmentColumns([]string{`app_name`, `version`, `type`, `repo_key`, `work_dir`,
			`env_file`, `vars`, `status`, `logs`, `installed_by`, `installed_at`,
			`ai_account_uuid`, `ai_model`, `updated`}),
	}).Create(m).Error
}

// UpdateStatus 仅更新安装状态与日志。
func (r *Repo) UpdateStatus(id uint, status, logs string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.Installed{}).Where(`id = ?`, id).
		Updates(map[string]interface{}{`status`: status, `logs`: logs, `updated`: util.ToUint(time.Now().Unix())}).Error
}

// UpdateAppMeta 回填安装记录的分类 / 简介 / 作者副本（来自应用描述）。
// fields 只应包含非空项：商店描述缺某个字段时就跳过该列，绝不把已有副本写成空
// （空字符串在 SQL 里是实打实的赋值，会把老记录的分类 / 作者筛选命中能力抹掉）。
func (r *Repo) UpdateAppMeta(id uint, fields map[string]string) error {
	updates := make(map[string]interface{}, len(fields)+1)
	for column, value := range fields {
		if strings.Compare(value, ``) == 0 {
			continue
		}
		updates[column] = value
	}
	if len(updates) == 0 {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	updates[`updated`] = util.ToUint(time.Now().Unix())
	return dbx.Model(&storedata.Installed{}).Where(`id = ?`, id).Updates(updates).Error
}

// Delete 按 ID 删除安装记录。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&storedata.Installed{}, id).Error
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

// ListAll 返回全部安装记录（不筛选、不分页），供批量更新检测遍历。
func (r *Repo) ListAll() ([]*storedata.Installed, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.Installed{}
	if err := dbx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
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
	if query.Ident != nil && strings.Compare(*query.Ident, ``) != 0 {
		tx = tx.Where(`ident = ?`, *query.Ident)
	}
	if query.RepoKey != nil && strings.Compare(*query.RepoKey, ``) != 0 {
		tx = tx.Where(`repo_key = ?`, *query.RepoKey)
	}
	if query.Category != nil {
		tx = tx.Where(`category = ?`, *query.Category)
	}
	if query.Type != nil {
		tx = tx.Where(`type = ?`, *query.Type)
	}
	if query.Author != nil {
		tx = tx.Where(`author = ?`, *query.Author)
	}
	// 关键字口径对齐应用市场：标识 / 名称 / 简介 / 作者 / 分类 任一命中即保留
	if kw := strings.TrimSpace(query.Keyword); strings.Compare(kw, ``) != 0 {
		like := `%` + kw + `%`
		tx = tx.Where(`ident LIKE ? OR app_name LIKE ? OR summary LIKE ? OR author LIKE ? OR category LIKE ?`,
			like, like, like, like, like)
	}
	return tx
}

// UpdateRepoKey 把某仓库键下的安装记录迁移到新仓库键（唯一 KEY 上线后的历史数据迁移；
// 新旧键一致或无匹配行时为幂等空操作）。
func (r *Repo) UpdateRepoKey(oldKey, newKey string) error {
	if strings.Compare(oldKey, ``) == 0 || strings.Compare(oldKey, newKey) == 0 {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.Installed{}).Where(`repo_key = ?`, oldKey).
		Update(`repo_key`, newKey).Error
}

// ListForReport 返回上报安装统计所需的全部已安装应用（只读标识 / 名称 / 版本 / 仓库键）。
//
// 与 List 的区别：不分页、不带工作目录等本机信息 —— 上报只需要「装着什么」，
// 不采集安装路径 / 环境变量等属于使用者的内容。
func (r *Repo) ListForReport() ([]*storedata.Installed, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.Installed{}
	err = dbx.Model(&storedata.Installed{}).
		Select(`ident`, `app_name`, `version`, `repo_key`).
		Find(&rows).Error
	return rows, err
}
