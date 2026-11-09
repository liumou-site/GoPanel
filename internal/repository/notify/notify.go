// Package notify 站内消息通知数据仓储：消息落库（主库 SQLite / MySQL / PostgreSQL）。
package notify

import (
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"

	store "cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

// Repo 消息通知仓储
type Repo struct{}

// New 创建仓储
func New() *Repo { return &Repo{} }

// db 获取数据库连接
func (r *Repo) db() (*gorm.DB, error) {
	return store.GetDB()
}

// Ready 数据库是否可用（未初始化时服务层走内存兜底缓冲）
func (r *Repo) Ready() bool {
	dbx, err := r.db()
	return err == nil && dbx != nil
}

// Create 写入一条消息（ID 由数据库自增分配）
func (r *Repo) Create(m *notifydata.Message) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Create(m).Error
}

// ListSince 增量拉取：ID 大于 sinceID 的消息（倒序，limit<=0 不限）
func (r *Repo) ListSince(sinceID int64, limit int) ([]*notifydata.Message, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	tx := dbx.Model(&notifydata.Message{}).Where(`id > ?`, sinceID)
	rows := make([]*notifydata.Message, 0)
	if limit > 0 {
		tx = tx.Limit(limit)
	}
	err = tx.Order(`id DESC`).Find(&rows).Error
	return rows, err
}

// ListBy 通知中心分页查询（级别 / 已读筛选），返回当前筛选总数。
// query 为 nil 时按「全部、默认分页」处理（与 buildQueryOf 的 nil 兜底一致）。
func (r *Repo) ListBy(query *notifydata.QueryRequest) ([]*notifydata.Message, int64, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, 0, err
	}
	if query == nil {
		query = &notifydata.QueryRequest{Page: 1, Size: 20}
	}
	tx := buildQueryOf(dbx, query)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]*notifydata.Message, 0, query.Size)
	err = tx.Order(`id DESC`).Limit(query.Size).
		Offset((query.Page - 1) * query.Size).Find(&rows).Error
	return rows, total, err
}

// CountUnread 未读总数
func (r *Repo) CountUnread() (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var count int64
	err = dbx.Model(&notifydata.Message{}).Where(`read = ?`, false).Count(&count).Error
	return count, err
}

// CountAll 消息总数
func (r *Repo) CountAll() (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var count int64
	err = dbx.Model(&notifydata.Message{}).Count(&count).Error
	return count, err
}

// MarkRead 标记已读：id>0 标记单条，id==0 标记全部未读。
// 返回本次标记条数（重复标记不计数）。
func (r *Repo) MarkRead(id int64) (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	tx := dbx.Model(&notifydata.Message{}).Where(`read = ?`, false)
	if id > 0 {
		tx = tx.Where(`id = ?`, id)
	}
	res := tx.Update(`read`, true)
	return res.RowsAffected, res.Error
}

// Delete 删除单条消息，返回删除条数
func (r *Repo) Delete(id int64) (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	res := dbx.Where(`id = ?`, id).Delete(&notifydata.Message{})
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, berrors.ErrNotFound
	}
	return res.RowsAffected, nil
}

// buildQueryOf 组装带条件的查询。
//
// 必须先 Model(&Message{})：否则无条件查询时语句里没有表名，
// Count 会以「Table not set」直接失败（通知中心不带筛选就打不开）。
func buildQueryOf(dbx *gorm.DB, query *notifydata.QueryRequest) *gorm.DB {
	tx := dbx.Model(&notifydata.Message{})
	if query == nil {
		return tx
	}
	if query.Level != `` {
		tx = tx.Where(`level = ?`, query.Level)
	}
	switch query.Read {
	case notifydata.ReadFilterUnread:
		tx = tx.Where(`read = ?`, false)
	case notifydata.ReadFilterRead:
		tx = tx.Where(`read = ?`, true)
	}
	return tx
}
