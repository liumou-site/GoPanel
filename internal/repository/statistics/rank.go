// rank.go 公共统计页的分布 / 排行聚合查询。
//
// 全部按实例去重统计（「多少台机器在用这个版本 / 这个应用」），
// 而不是事件次数——排行要回答的是「有多少人在用」，不是「被上报了多少次」。
package statistics

import (
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// TopVersions 版本号分布（按实例数降序，limit 控制返回条数）。
func (r *Repo) TopVersions(limit int) ([]*statdata.VersionRank, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := []*statdata.VersionRank{}
	err = dbx.Model(&statdata.Installation{}).
		Select(`version, channel, COUNT(*) AS instances`).
		Where(`version <> ''`).
		Group(`version, channel`).
		Order(`instances DESC, version DESC`).
		Limit(limit).Scan(&rows).Error
	return rows, err
}

// TopArchs 架构分布（按实例数降序）。
func (r *Repo) TopArchs(limit int) ([]*statdata.ArchRank, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := []*statdata.ArchRank{}
	err = dbx.Model(&statdata.Installation{}).
		Select(`arch, COUNT(*) AS instances`).
		Where(`arch <> ''`).
		Group(`arch`).
		Order(`instances DESC, arch ASC`).
		Limit(limit).Scan(&rows).Error
	return rows, err
}

// TopApps 应用安装次数排行（installed_at 字段为应用行的首次上报时间）。
func (r *Repo) TopApps(limit int, since uint) ([]*statdata.AppRank, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	cond := dbx.Model(&statdata.AppInstall{}).
		Select(`app_ident AS ident,
		        MAX(app_name) AS name,
		        MAX(repo_key) AS repo_key,
		        COUNT(*) AS installs,
		        MAX(version) AS latest_version`).
		Where(`app_ident <> ''`)
	if since > 0 {
		cond = cond.Where(`updated >= ?`, since)
	}
	rows := []*statdata.AppRank{}
	err = cond.Group(`app_ident`).
		Order(`installs DESC, ident ASC`).
		Limit(limit).Scan(&rows).Error
	return rows, err
}

// AppInstalls 批量取指定应用的安装次数（主程序商店页按安装次数排序用）。
// 返回值以规范化后的应用标识为键；未出现过的应用不在 map 里（按 0 处理）。
func (r *Repo) AppInstalls(idents []string) (map[string]int64, error) {
	out := make(map[string]int64, len(idents))
	if len(idents) == 0 {
		return out, nil
	}
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	type row struct {
		AppIdent string // 应用标识
		Installs int64  // 安装次数
	}
	rows := []row{}
	err = dbx.Model(&statdata.AppInstall{}).
		Select(`app_ident, COUNT(*) AS installs`).
		Where(`app_ident IN ?`, idents).
		Group(`app_ident`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		out[item.AppIdent] = item.Installs
	}
	return out, nil
}

// Trend 最近 since 秒内每天新增的安装实例数。
//
// 取原始秒级时间戳回来在服务层切天：SQLite 用 strftime、MySQL 用 DATE_FORMAT，
// 写进 SQL 就锁死一种数据库；面板支持两种，只有「取回来自己算」是通用口径。
func (r *Repo) Trend(since uint) ([]uint, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	rows := []uint{}
	err = dbx.Model(&statdata.Installation{}).
		Where(`first_at >= ?`, since).
		Order(`first_at ASC`).
		Pluck(`first_at`, &rows).Error
	return rows, err
}
