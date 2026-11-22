// Package storeapp 商店应用仓储。
//
// 迁移自 backend/repository/store_app_repository.go：
// DB 经 store.GetDB 获取，UPSERT/查询条件与旧行为一致。
package storeapp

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

// Repo 商店应用数据访问。
type Repo struct{}

// New 创建应用仓储。
func New() *Repo { return &Repo{} }

// Upsert 按 (repo_key, ident) 幂等写入应用。
func (r *Repo) Upsert(m *storedata.App) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	m.SyncedAt = m.Created
	return dbx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: `repo_key`}, {Name: `ident`}},
		DoUpdates: clause.AssignmentColumns([]string{`name`, `version`, `category`, `icon`, `homepage`,
			`repository`, `license`, `author`, `summary`, `description`, `tags`, `requires`,
			`channel`, `channels`, `arch`, `updated_at`, `spec`, `file`, `synced_at`, `updated`}),
	}).Create(m).Error
}

// UpdateImageTag 更新应用的实际镜像 tag。
// 同步已不再查询应用版本，正常流程不会调用本方法；保留它用于兼容旧数据与
// 测试造数。用 UpdateColumn 跳过 GORM 的 updated_at 自动时间戳，避免把
// 声明字段写入的应用更新时间冲成写入时刻。
func (r *Repo) UpdateImageTag(repoKey, ident, tag string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.App{}).
		Where(`repo_key = ? AND ident = ?`, repoKey, ident).
		UpdateColumn(`image_tag`, tag).Error
}

// ClearImageTags 清空某仓库源的历史 image_tag。
// 商店同步只取仓库清单，不再逐应用查询最新版本，落库值不应继续参与展示。
func (r *Repo) ClearImageTags(repoKey string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.App{}).
		Where(`repo_key = ?`, repoKey).
		UpdateColumn(`image_tag`, ``).Error
}

// DeleteByRepoKeyExcept 删除某仓库源下不再存在的应用。
func (r *Repo) DeleteByRepoKeyExcept(repoKey string, keep []string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	db := dbx.Where(`repo_key = ?`, repoKey)
	if len(keep) > 0 {
		db = db.Where(`ident NOT IN ?`, keep)
	}
	return db.Delete(&storedata.App{}).Error
}

// DeleteByRepoKey 删除某仓库源的全部应用。
func (r *Repo) DeleteByRepoKey(repoKey string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`repo_key = ?`, repoKey).Delete(&storedata.App{}).Error
}

// DeleteByID 按主键删除单条应用记录（离线导入应用的移除使用）。
func (r *Repo) DeleteByID(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&storedata.App{}, id).Error
}

// GetBy 按查询条件取单条应用；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *storedata.AppQueryRequest) (*storedata.App, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &storedata.App{}
	if err := buildStoreAppQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 查询应用列表（关键字过滤在服务层完成，此处仅做条件与排序）。
func (r *Repo) List(query *storedata.AppQueryRequest) ([]*storedata.App, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.App{}
	err = buildStoreAppQuery(dbx, query).Order(`name ASC, id ASC`).Find(&rows).Error
	return rows, err
}

// ListCategories 统计各分类的应用数量。
func (r *Repo) ListCategories() (map[string]int, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type categoryCount struct {
		Category string // 应用分类
		Total    int    // 该分类应用数量
	}
	rows := []categoryCount{}
	if err := dbx.Model(&storedata.App{}).
		Select(`category, COUNT(*) AS total`).Group(`category`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.Category] = row.Total
	}
	return out, nil
}

// ListAuthors 统计各作者 / 团队名下的应用数量（空作者不统计）。
// 供前端「按作者筛选」下拉使用，与分类统计同样是轻量聚合查询。
func (r *Repo) ListAuthors() (map[string]int, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type authorCount struct {
		Author string // 应用作者 / 团队
		Total  int    // 该作者应用数量
	}
	rows := []authorCount{}
	if err := dbx.Model(&storedata.App{}).
		Select(`author, COUNT(*) AS total`).
		Where(`author IS NOT NULL AND author <> ?`, ``).
		Group(`author`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.Author] = row.Total
	}
	return out, nil
}

// Count 统计应用总数。
func (r *Repo) Count() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&storedata.App{}).Count(&total).Error
	return total, err
}

// CountByRepoKeys 按仓库 KEY 统计应用数量（无应用的 KEY 不在返回 map 中）。
func (r *Repo) CountByRepoKeys(keys []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(keys) == 0 {
		return out, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []struct {
		RepoKey string
		Count   int64
	}{}
	err = dbx.Model(&storedata.App{}).
		Select(`repo_key`, `COUNT(*) AS count`).
		Where(`repo_key IN ?`, keys).
		Group(`repo_key`).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		out[item.RepoKey] = item.Count
	}
	return out, nil
}

// buildStoreAppQuery 构建应用查询条件。
func buildStoreAppQuery(db *gorm.DB, query *storedata.AppQueryRequest) *gorm.DB {
	tx := db.Model(&storedata.App{})
	if query == nil {
		return tx
	}
	if query.ID != nil {
		tx = tx.Where(`id = ?`, *query.ID)
	}
	if query.Ident != nil && *query.Ident != `` {
		tx = tx.Where(`ident = ?`, *query.Ident)
	}
	if query.RepoKey != nil && *query.RepoKey != `` {
		tx = tx.Where(`repo_key = ?`, *query.RepoKey)
	}
	if query.Category != nil && *query.Category != `` {
		tx = tx.Where(`category = ?`, *query.Category)
	}
	if query.Author != nil && *query.Author != `` {
		tx = tx.Where(`author = ?`, *query.Author)
	}
	// 渠道与架构列以「,a,b,」形式存储，用带逗号的 LIKE 精确匹配单项
	if query.Channel != nil && *query.Channel != `` {
		tx = tx.Where(`channels LIKE ?`, `%,`+*query.Channel+`,%`)
	}
	if query.Arch != nil && *query.Arch != `` {
		tx = tx.Where(`(arch = ? OR arch LIKE ?)`, ``, `%,`+*query.Arch+`,%`)
	}
	if keyword := strings.TrimSpace(query.Keyword); keyword != `` {
		like := `%` + keyword + `%`
		// 与 service 层 MatchesKeyword 的字段保持一致：应用名 / 标识 / 简介 /
		// 标签 / 分类 / 作者 / 发布者都必须参与 SQL 预筛，否则作者、发布者
		// 关键字会在这里被提前筛掉，永远到不了服务层。
		tx = tx.Where(`name LIKE ? OR ident LIKE ? OR summary LIKE ? OR tags LIKE ? OR category LIKE ? OR author LIKE ? OR publisher LIKE ?`,
			like, like, like, like, like, like, like)
	}
	return tx
}

// UpdateRepoKey 把某仓库键下的应用记录迁移到新仓库键（唯一 KEY 上线后的历史数据迁移；
// 新旧键一致或无匹配行时为幂等空操作）。
func (r *Repo) UpdateRepoKey(oldKey, newKey string) error {
	if oldKey == `` || oldKey == newKey {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.App{}).Where(`repo_key = ?`, oldKey).
		Update(`repo_key`, newKey).Error
}
