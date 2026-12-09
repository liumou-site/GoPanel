// Package backuprecord 备份记录仓储：统一备份中心的账本读写。
package backuprecord

import (
	"errors"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

// Repo 备份记录仓储
type Repo struct{}

// New 创建仓储
func New() *Repo { return &Repo{} }

// timeNow 当前时间（测试可替换）
var timeNow = time.Now

// db 获取数据库连接
func (r *Repo) db() (*gorm.DB, error) { return store.GetDB() }

// Create 新建记录
func (r *Repo) Create(m *backupdata.BackupRecord) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(timeNow().Unix())
	return dbx.Create(m).Error
}

// Update 保存记录
func (r *Repo) Update(m *backupdata.BackupRecord) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Save(m).Error
}

// GetBy 按 ID 查询记录
func (r *Repo) GetBy(id uint) (*backupdata.BackupRecord, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m backupdata.BackupRecord
	if err := dbx.Where(`id = ?`, id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// List 分页查询记录（列表不返回 manifest 正文）。
// query 为 nil 时按「全部、默认分页」处理（与 buildQueryOf 的 nil 兜底一致）。
func (r *Repo) List(query *backupdata.RecordQuery) ([]*backupdata.BackupRecord, int64, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, 0, err
	}
	if query == nil {
		query = &backupdata.RecordQuery{Page: 1, Size: 20}
	}
	db := r.buildQueryOf(dbx, query).Omit(`manifest`)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]*backupdata.BackupRecord, 0, query.Size)
	if err := db.Order(`created DESC`).Limit(query.Size).
		Offset((query.Page - 1) * query.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Delete 删除记录行
func (r *Repo) Delete(id uint) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&backupdata.BackupRecord{}).Error
}

// ListByTarget 按「计划 + 目标」查询历史记录（保留策略计份数用，仅取必要列）
func (r *Repo) ListByTarget(planId uint, targetType, targetName string) ([]*backupdata.BackupRecord, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := make([]*backupdata.BackupRecord, 0, 8)
	err = dbx.Model(&backupdata.BackupRecord{}).
		Select(`id`, `plan_id`, `target_type`, `target_name`, `file_name`, `status`, `created`).
		Where(`plan_id = ? AND target_type = ? AND target_name = ?`, planId, targetType, targetName).
		Order(`created DESC`).
		Find(&rows).Error
	return rows, err
}

// ListRunningTargets 查询指定计划下运行中的目标名（防重叠执行）
func (r *Repo) HasRunningByTarget(targetType, targetName string) (bool, error) {
	dbx, err := r.db()
	if err != nil {
		return false, err
	}
	var count int64
	err = dbx.Model(&backupdata.BackupRecord{}).
		Where(`target_type = ? AND target_name = ? AND status = ?`, targetType, targetName, backupdata.StatusRunning).
		Count(&count).Error
	return count > 0, err
}

// MarkRunningFailed 启动恢复：把全部 running 记录置为 failed（面板重启中断）
func (r *Repo) MarkRunningFailed(reason string) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Model(&backupdata.BackupRecord{}).
		Where(`status IN ?`, []string{backupdata.StatusWaiting, backupdata.StatusRunning}).
		Updates(map[string]interface{}{
			`status`:  backupdata.StatusFailed,
			`message`: reason,
		}).Error
}

// Stats 概览统计（总数 / 成功 / 失败 / 总大小 / 最近备份时间）
func (r *Repo) Stats() (*backupdata.StatsView, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	view := &backupdata.StatsView{}
	if err := dbx.Model(&backupdata.BackupRecord{}).Select(
		`COUNT(*) AS total`,
		`COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0) AS success`,
		`COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS failed`,
		`COALESCE(SUM(CASE WHEN status = 'success' THEN size ELSE 0 END), 0) AS total_size`,
		`COALESCE(MAX(CASE WHEN status = 'success' THEN created ELSE 0 END), 0) AS last_backup_at`,
	).Scan(view).Error; err != nil {
		return nil, err
	}
	return view, nil
}

// buildQueryOf 组装带条件的查询（必须先 Model，否则无条件 Count 报 Table not set）
func (r *Repo) buildQueryOf(dbx *gorm.DB, query *backupdata.RecordQuery) *gorm.DB {
	tx := dbx.Model(&backupdata.BackupRecord{})
	if query == nil {
		return tx
	}
	if backupdata.ValidTarget(query.TargetType) {
		tx = tx.Where(`target_type = ?`, query.TargetType)
	}
	if backupdata.ValidRecordStatus(query.Status) {
		tx = tx.Where(`status = ?`, query.Status)
	}
	if backupdata.ValidTrigger(query.Trigger) {
		tx = tx.Where(`trigger = ?`, query.Trigger)
	}
	if query.AccountId > 0 {
		tx = tx.Where(`account_id = ?`, query.AccountId)
	}
	if query.PlanId > 0 {
		tx = tx.Where(`plan_id = ?`, query.PlanId)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`target_name LIKE ? OR file_name LIKE ?`, like, like)
	}
	return tx
}
