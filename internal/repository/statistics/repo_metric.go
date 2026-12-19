// repo_metric.go 仓库收藏 / Fork / 提交次数每日快照的读写。
//
// 后台采集按 (platform, repo, date) 幂等 upsert 当天快照；读接口取最新一行作为
// 当前值，并按日期区间取趋势原始快照（缺日补值由服务层完成）。
package statistics

import (
	"errors"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UpsertRepoMetric 幂等写入某平台仓库的当天快照（同平台同仓库同日只保留一行）。
func (r *Repo) UpsertRepoMetric(m *statdata.RepoMetric) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: `platform`}, {Name: `repo`}, {Name: `date`}},
		DoUpdates: clause.AssignmentColumns([]string{`stars`, `forks`, `commits`, `updated`}),
	}).Create(m).Error
}

// LatestRepoMetric 取某平台仓库最新的一条快照；不存在返回 (nil, nil)。
func (r *Repo) LatestRepoMetric(platform, repo string) (*statdata.RepoMetric, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	m := &statdata.RepoMetric{}
	err = dbx.Where(`platform = ? AND repo = ?`, platform, repo).
		Order(`date DESC`).First(m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// LatestRepoMetricBefore 取指定日期之前（不含该日期）最近的一条快照；不存在返回 (nil, nil)。
func (r *Repo) LatestRepoMetricBefore(platform, repo, date string) (*statdata.RepoMetric, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	m := &statdata.RepoMetric{}
	err = dbx.Where(`platform = ? AND repo = ? AND date < ?`, platform, repo, date).
		Order(`date DESC`).First(m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// ListRepoMetrics 取某平台仓库在 [fromDate, toDate] 区间内的每日快照（日期升序）。
func (r *Repo) ListRepoMetrics(platform, repo, fromDate, toDate string) ([]*statdata.RepoMetric, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := []*statdata.RepoMetric{}
	err = dbx.Where(`platform = ? AND repo = ? AND date >= ? AND date <= ?`, platform, repo, fromDate, toDate).
		Order(`date ASC`).Find(&rows).Error
	return rows, err
}
