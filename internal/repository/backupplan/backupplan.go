// Package backupplan 定时备份计划仓储。
package backupplan

import (
	"errors"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"gorm.io/gorm"
)

// Repo 备份计划仓储
type Repo struct{}

// New 创建仓储
func New() *Repo { return &Repo{} }

// timeNow 当前时间（测试可替换）
var timeNow = time.Now

// db 获取数据库连接
func (r *Repo) db() (*gorm.DB, error) { return store.GetDB() }

// Create 新建计划
func (r *Repo) Create(m *backupdata.BackupPlan) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(timeNow().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 保存计划
func (r *Repo) Update(m *backupdata.BackupPlan) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(timeNow().Unix())
	return dbx.Save(m).Error
}

// Delete 删除计划
func (r *Repo) Delete(id uint) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&backupdata.BackupPlan{}).Error
}

// GetBy 按 ID 查询计划
func (r *Repo) GetBy(id uint) (*backupdata.BackupPlan, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m backupdata.BackupPlan
	if err := dbx.Where(`id = ?`, id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// List 查询全部计划（按创建时间倒序）
func (r *Repo) List() ([]*backupdata.BackupPlan, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := make([]*backupdata.BackupPlan, 0, 8)
	if err := dbx.Model(&backupdata.BackupPlan{}).
		Order(`created DESC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListEnabled 查询启用的计划（调度器启动重建条目用）
func (r *Repo) ListEnabled() ([]*backupdata.BackupPlan, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := make([]*backupdata.BackupPlan, 0, 8)
	if err := dbx.Model(&backupdata.BackupPlan{}).
		Where(`enabled = ?`, true).
		Order(`created DESC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// SetRunning 标记计划执行状态（进程内互斥之外的持久化兜底）
func (r *Repo) SetRunning(id uint, running bool) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Model(&backupdata.BackupPlan{}).
		Where(`id = ?`, id).
		Update(`running`, running).Error
}

// UpdateRunState 计划执行完成后回写运行结果与下次执行时间
func (r *Repo) UpdateRunState(p backupdata.UpdateRunStateParams) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Model(&backupdata.BackupPlan{}).
		Where(`id = ?`, p.ID).
		Updates(map[string]interface{}{
			`last_run_at`:  p.LastRunAt,
			`last_status`:  p.Status,
			`last_message`: p.Message,
			`next_run_at`:  p.NextRunAt,
			`updated`:      util.ToUint(timeNow().Unix()),
		}).Error
}

// ClearRunning 启动恢复：把全部 running 标记清零（面板重启中断）
func (r *Repo) ClearRunning() error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Model(&backupdata.BackupPlan{}).
		Where(`running = ?`, true).
		Update(`running`, false).Error
}
