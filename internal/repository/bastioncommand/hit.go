// hit.go 命令审计记录的写入与查询。
package bastioncommand

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// CreateHit 写入一条命令审计记录。
func (r *Repo) CreateHit(m *bastiondata.CommandHit) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	return dbx.Create(m).Error
}

// ListHits 分页查询命令审计记录（按时间倒序）。
//
// 过滤条件：session_id / username / host_uuid / blocked（nil 表示不过滤）
// / from / to（Unix 秒区间）/ keyword（命令模糊）。
func (r *Repo) ListHits(q *bastiondata.CommandQuery) ([]*bastiondata.CommandHit, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	tx := dbx.Model(&bastiondata.CommandHit{})
	if strings.Compare(q.SessionId, ``) != 0 {
		tx = tx.Where(`session_id = ?`, q.SessionId)
	}
	if strings.Compare(q.Username, ``) != 0 {
		tx = tx.Where(`username = ?`, q.Username)
	}
	if strings.Compare(q.HostUuid, ``) != 0 {
		tx = tx.Where(`host_uuid = ?`, q.HostUuid)
	}
	if q.Blocked != nil {
		tx = tx.Where(`blocked = ?`, *q.Blocked)
	}
	if q.From > 0 {
		tx = tx.Where(`created >= ?`, q.From)
	}
	if q.To > 0 {
		tx = tx.Where(`created <= ?`, q.To)
	}
	if strings.Compare(q.Keyword, ``) != 0 {
		tx = tx.Where(`command LIKE ?`, `%`+q.Keyword+`%`)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]*bastiondata.CommandHit, 0, q.Size)
	if err := tx.Order(`id desc`).Offset(q.Offset()).Limit(q.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// SessionHits 返回某会话的全部命令（按时间正序，供会话详情回看）。
func (r *Repo) SessionHits(sessionID string, limit int) ([]*bastiondata.CommandHit, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows := make([]*bastiondata.CommandHit, 0, limit)
	q := dbx.Where(`session_id = ?`, sessionID).Order(`id asc`).Limit(limit)
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
