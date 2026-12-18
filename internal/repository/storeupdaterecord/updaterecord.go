// Package storeupdaterecord 应用更新记录仓储。
package storeupdaterecord

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// Repo 应用更新记录数据访问。
type Repo struct{}

// New 创建更新记录仓储。
func New() *Repo { return &Repo{} }

// Create 写入一条更新记录。
func (r *Repo) Create(row *storedata.UpdateRecord) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Create(row).Error
}

// Finish 更新任务的终态与结束时间。
func (r *Repo) Finish(id uint, status, message string, finishedAt int64) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&storedata.UpdateRecord{}).Where(`id = ?`, id).
		Updates(map[string]interface{}{`status`: status, `message`: message, `finished_at`: finishedAt}).Error
}

// List 分页查询更新记录（按开始时间倒序）。
func (r *Repo) List(query *storedata.UpdateRecordQuery) ([]*storedata.UpdateRecord, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	query.Normalize()
	db := dbx.Model(&storedata.UpdateRecord{})
	if v := strings.TrimSpace(query.Ident); v != "" {
		db = db.Where(`ident = ?`, v)
	}
	if v := strings.TrimSpace(query.Trigger); v != "" {
		db = db.Where(`trigger = ?`, v)
	}
	if v := strings.TrimSpace(query.Status); v != "" {
		db = db.Where(`status = ?`, v)
	}
	if v := strings.TrimSpace(query.Keyword); v != "" {
		like := `%` + v + `%`
		db = db.Where(`ident LIKE ? OR app_name LIKE ?`, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]*storedata.UpdateRecord, 0)
	if err := db.Order(`started_at DESC, id DESC`).Offset((query.Page - 1) * query.Size).Limit(query.Size).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
