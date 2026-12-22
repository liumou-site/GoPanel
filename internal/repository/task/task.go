// Package task 任务中心数据仓储：任务行落库（主库 SQLite / MySQL / PostgreSQL）。
package task

import (
	"errors"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	store "cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 任务仓储
type Repo struct{}

// New 创建仓储
func New() *Repo { return &Repo{} }

// timeNow 当前时间（包级变量，测试可替换）
var timeNow = time.Now

// db 获取数据库连接
func (r *Repo) db() (*gorm.DB, error) {
	return store.GetDB()
}

// Create 新建任务行（状态 running）
func (r *Repo) Create(m *taskdata.Task) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(timeNow().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 保存任务行（步骤推进 / 日志追加 / 终态）
func (r *Repo) Update(m *taskdata.Task) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(timeNow().Unix())
	return dbx.Save(m).Error
}

// GetBy 按 ID 查询任务（含日志）
func (r *Repo) GetBy(id string) (*taskdata.Task, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m taskdata.Task
	if err := dbx.Where(`id = ?`, id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// List 分页查询任务（列表不含日志正文，详情接口单独取）。
// query 为 nil 时按「全部、默认分页」处理（与 buildQueryOf 的 nil 兜底一致）。
func (r *Repo) List(query *taskdata.QueryRequest) ([]*taskdata.Task, int64, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, 0, err
	}
	if query == nil {
		query = &taskdata.QueryRequest{Page: 1, Size: 20}
	}
	// 列表只回结构化字段：日志正文与命令行（commands）可能很长，
	// 都属于「点开详情才需要」的内容，不进列表响应
	db := r.buildQueryOf(dbx, query).Omit(`logs`, `commands`)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]*taskdata.Task, 0, query.Size)
	if err := db.Order(`created DESC`).Limit(query.Size).
		Offset((query.Page - 1) * query.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Delete 删除任务行
func (r *Repo) Delete(id string) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&taskdata.Task{}).Error
}

// CountRunning 统计运行中的任务数（角标）
func (r *Repo) CountRunning() (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var count int64
	err = dbx.Model(&taskdata.Task{}).
		Where(`status = ?`, taskdata.StatusRunning).Count(&count).Error
	return count, err
}

// HasRunningByResource 同一资源是否存在运行中的任务（防重入）
func (r *Repo) HasRunningByResource(typ string, resourceUuid string) (bool, error) {
	dbx, err := r.db()
	if err != nil {
		return false, err
	}
	var count int64
	err = dbx.Model(&taskdata.Task{}).
		Where(`type = ? AND resource_uuid = ? AND status = ?`, typ, resourceUuid, taskdata.StatusRunning).
		Count(&count).Error
	return count > 0, err
}

// GetRunningByResource 查询指定资源当前运行中的任务（不存在返回 nil, nil）。
// 用于安装中的已安装记录反查当前安装任务 ID，供前端重新打开进度弹窗。
func (r *Repo) GetRunningByResource(typ string, resourceUuid string) (*taskdata.Task, error) {
	if strings.Compare(strings.TrimSpace(resourceUuid), ``) == 0 {
		return nil, nil
	}
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m taskdata.Task
	err = dbx.Omit(`logs`, `commands`).
		Where(`type = ? AND resource_uuid = ? AND status = ?`, typ, resourceUuid, taskdata.StatusRunning).
		Order(`created DESC`).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// MarkRunningFailed 启动恢复：把全部 running 任务置为 failed（面板重启中断）
func (r *Repo) MarkRunningFailed(reason string) (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	res := dbx.Model(&taskdata.Task{}).
		Where(`status = ?`, taskdata.StatusRunning).
		Updates(map[string]interface{}{
			`status`:    taskdata.StatusFailed,
			`error_msg`: reason,
			`updated`:   timeNow().Unix(),
		})
	return res.RowsAffected, res.Error
}

// buildQueryOf 组装带条件的查询。
//
// 必须先 Model(&Task{})：否则无条件查询时语句里没有表名，
// Count 会以「Table not set」直接失败（任务列表不带筛选就打不开）。
func (r *Repo) buildQueryOf(dbx *gorm.DB, query *taskdata.QueryRequest) *gorm.DB {
	tx := dbx.Model(&taskdata.Task{})
	if query == nil {
		return tx
	}
	if strings.Compare(query.Id, ``) != 0 {
		tx = tx.Where(`id = ?`, query.Id)
	}
	if strings.Compare(query.Type, ``) != 0 {
		tx = tx.Where(`type = ?`, query.Type)
	}
	if taskdata.ValidStatus(query.Status) {
		tx = tx.Where(`status = ?`, query.Status)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		tx = tx.Where(`name LIKE ?`, `%`+query.Keyword+`%`)
	}
	return tx
}
