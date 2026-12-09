// Package storeapptag 应用版本 tag 快照仓储（每日同步写入、安装向导读取）。
//
// 与商店其它仓储一致：DB 经 store.GetDB 获取，按 (repo_key, ident, type)
// 幂等 UPSERT，未命中返回 berrors.ErrNotFound。
package storeapptag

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

// Repo tag 快照数据访问。
type Repo struct{}

// New 创建快照仓储。
func New() *Repo { return &Repo{} }

// Upsert 按 (repo_key, ident, type) 幂等写入快照。
func (r *Repo) Upsert(m *storedata.AppTag) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: `repo_key`}, {Name: `ident`}, {Name: `type`}},
		DoUpdates: clause.AssignmentColumns([]string{`spec_hash`, `platform`, `source`, `tags`,
			`tag_count`, `warning`, `synced_at`, `attempt_at`, `updated`}),
	}).Create(m).Error
}

// GetBy 按条件取单条快照；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *storedata.AppTagQueryRequest) (*storedata.AppTag, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &storedata.AppTag{}
	if err := buildQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// ListAll 取全部快照（每日同步判断哪些应用已到期）。
func (r *Repo) ListAll() ([]*storedata.AppTag, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*storedata.AppTag{}
	err = dbx.Model(&storedata.AppTag{}).Find(&rows).Error
	return rows, err
}

// DeleteByRepoKeyExcept 删除某仓库源下应用已不存在的快照（仓库同步后清理）。
func (r *Repo) DeleteByRepoKeyExcept(repoKey string, keep []string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	db := dbx.Where(`repo_key = ?`, repoKey)
	if len(keep) > 0 {
		db = db.Where(`ident NOT IN ?`, keep)
	}
	return db.Delete(&storedata.AppTag{}).Error
}

// DeleteByKey 删除单个应用的快照（应用已被仓库同步移除时清理）。
func (r *Repo) DeleteByKey(repoKey, ident string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`repo_key = ? AND ident = ?`, repoKey, ident).Delete(&storedata.AppTag{}).Error
}

// DeleteByRepoKey 删除某仓库源的全部快照（删除仓库源时清理）。
func (r *Repo) DeleteByRepoKey(repoKey string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`repo_key = ?`, repoKey).Delete(&storedata.AppTag{}).Error
}

// buildQuery 构建快照查询条件（指针字段非空才算条件）。
func buildQuery(db *gorm.DB, query *storedata.AppTagQueryRequest) *gorm.DB {
	tx := db.Model(&storedata.AppTag{})
	if query == nil {
		return tx
	}
	if query.RepoKey != nil && strings.Compare(*query.RepoKey, ``) != 0 {
		tx = tx.Where(`repo_key = ?`, *query.RepoKey)
	}
	if query.Ident != nil && strings.Compare(*query.Ident, ``) != 0 {
		tx = tx.Where(`ident = ?`, *query.Ident)
	}
	if query.Type != nil && strings.Compare(*query.Type, ``) != 0 {
		tx = tx.Where(`type = ?`, *query.Type)
	}
	return tx
}
