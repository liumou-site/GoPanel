// Package bastionsession 堡垒机会话记录仓储。
//
// 与 sshhost 仓储一致：DB 经 store.GetDB 获取，只做数据访问，
// 不承载任何业务判断（状态流转与原因文案由 service 层决定）。
package bastionsession

import (
	"errors"
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 会话记录数据访问。
type Repo struct{}

// New 创建会话记录仓储。
func New() *Repo { return &Repo{} }

// Create 新增会话记录（Id 由数据库生成）。
func (r *Repo) Create(m *bastiondata.Session) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	m.Id = 0
	if m.Created == 0 {
		m.Created = now
	}
	m.Updated = now
	return dbx.Create(m).Error
}

// Finish 按会话号回写结束信息（状态 / 结束方式 / 原因 / 结束时间 / 录制信息）。
func (r *Repo) Finish(m *bastiondata.Session) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if m == nil || strings.Compare(m.SessionId, ``) == 0 {
		return berrors.ErrNotFound
	}
	updates := map[string]interface{}{
		`status`:      m.Status,
		`close_by`:    m.CloseBy,
		`err_msg`:     m.ErrMsg,
		`end_at`:      m.EndAt,
		`replay_path`: m.ReplayPath,
		`replay_size`: m.ReplaySize,
		`updated`:     util.ToUint(time.Now().Unix()),
	}
	res := dbx.Model(&bastiondata.Session{}).Where(`session_id = ?`, m.SessionId).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return berrors.ErrNotFound
	}
	return nil
}

// CloseAllOnline 把残留的 online 会话统一置为已结束（进程启动时调用，清理上次异常退出留下的脏数据）。
func (r *Repo) CloseAllOnline(closeBy, errMsg string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	now := util.ToUint(time.Now().Unix())
	res := dbx.Model(&bastiondata.Session{}).
		Where(`status = ?`, bastiondata.SessionStatusOnline).
		Updates(map[string]interface{}{
			`status`:   bastiondata.SessionStatusClosed,
			`close_by`: closeBy,
			`err_msg`:  errMsg,
			`end_at`:   now,
			`updated`:  now,
		})
	return res.RowsAffected, res.Error
}

// GetBySessionID 按会话号取单条记录；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBySessionID(sessionID string) (*bastiondata.Session, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &bastiondata.Session{}
	if err := dbx.Where(`session_id = ?`, sessionID).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询会话记录（按开始时间倒序）。
func (r *Repo) List(query *bastiondata.SessionQuery) ([]*bastiondata.Session, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildSessionQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*bastiondata.Session{}
	if err := db.Order(`start_at DESC, id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CountOnline 统计数据库中仍标记为 online 的会话数（与内存注册表互校）。
func (r *Repo) CountOnline() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&bastiondata.Session{}).
		Where(`status = ?`, bastiondata.SessionStatusOnline).
		Count(&total).Error
	return total, err
}

// buildSessionQuery 构造会话查询条件。
func buildSessionQuery(db *gorm.DB, query *bastiondata.SessionQuery) *gorm.DB {
	tx := db.Model(&bastiondata.Session{})
	if query == nil {
		return tx
	}
	if strings.Compare(query.SessionId, ``) != 0 {
		tx = tx.Where(`session_id = ?`, query.SessionId)
	}
	if strings.Compare(query.HostUuid, ``) != 0 {
		tx = tx.Where(`host_uuid = ?`, query.HostUuid)
	}
	if strings.Compare(query.Username, ``) != 0 {
		tx = tx.Where(`username = ?`, query.Username)
	}
	if strings.Compare(query.Status, ``) != 0 {
		tx = tx.Where(`status = ?`, query.Status)
	}
	if query.From > 0 {
		tx = tx.Where(`start_at >= ?`, query.From)
	}
	if query.To > 0 {
		tx = tx.Where(`start_at <= ?`, query.To)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`host_name LIKE ? OR host_addr LIKE ? OR account LIKE ? OR username LIKE ?`,
			like, like, like, like)
	}
	return tx
}
