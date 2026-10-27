// Package statistics 安装统计端仓储（写：上报落库；读：公共统计聚合）。
//
// 统计端只有一张「实例表」+ 一张「实例×应用表」，所有读接口都是聚合查询：
// 数据量上限跟着实例数走（每实例一行 + 每实例每应用一行），全表扫描可接受，
// 不需要额外的物化表或定时汇总任务。
package statistics

import (
	"errors"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 统计端数据访问。
type Repo struct{}

// New 创建统计端仓储。
func New() *Repo { return &Repo{} }

// db 取默认数据库（未初始化时返回 store 的错误）。
func (r *Repo) db() (*gorm.DB, error) { return store.GetDB() }

// GetInstallation 按安装 ID 取实例记录；不存在返回 (nil, nil)。
func (r *Repo) GetInstallation(installID string) (*statdata.Installation, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	m := &statdata.Installation{}
	err = dbx.Where(`install_id = ?`, installID).First(m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// CreateInstallation 新建实例记录（唯一键冲突时返回错误，由调用方降级为更新）。
func (r *Repo) CreateInstallation(m *statdata.Installation) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	m.Created, m.Updated = now, now
	return dbx.Create(m).Error
}

// UpdateInstallation 更新实例记录的可变字段（不含主键与安装 ID）。
func (r *Repo) UpdateInstallation(m *statdata.Installation) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Model(&statdata.Installation{}).Where(`id = ?`, m.Id).Updates(map[string]any{
		`app_key`:              m.AppKey,
		`version`:              m.Version,
		`channel`:              m.Channel,
		`os`:                   m.OS,
		`arch`:                 m.Arch,
		`package`:              m.Package,
		`install_count`:        m.InstallCount,
		`upgrade_count`:        m.UpgradeCount,
		`upgrade_failed_count`: m.UpgradeFailedCount,
		`app_count`:            m.AppCount,
		`last_ip`:              m.LastIP,
		`last_seen`:            m.LastSeen,
		`updated`:              m.Updated,
	}).Error
}

// UpsertAppInstall 幂等写入实例×应用行（同应用同实例只保留一行，更新版本与时间）。
func (r *Repo) UpsertAppInstall(rows []*statdata.AppInstall) error {
	if len(rows) == 0 {
		return nil
	}
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: `app_ident`}, {Name: `install_id`}},
		DoUpdates: clause.AssignmentColumns([]string{`app_name`, `repo_key`, `version`, `updated`}),
	}).Create(&rows).Error
}

// DeleteAppInstallExcept 删除该实例下不再存在的应用行（用户卸载应用后排行要跟着降）。
func (r *Repo) DeleteAppInstallExcept(installID string, keep []string) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	db := dbx.Where(`install_id = ?`, installID)
	if len(keep) > 0 {
		db = db.Where(`app_ident NOT IN ?`, keep)
	}
	return db.Delete(&statdata.AppInstall{}).Error
}

// CountInstallations 实例总数。
func (r *Repo) CountInstallations() (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&statdata.Installation{}).Count(&total).Error
	return total, err
}

// SumInstallation 对实例表的一组列求和（安装 / 升级 / 失败 / 应用数）。
type SumInstallation struct {
	Installs      int64 // 安装事件总和
	Upgrades      int64 // 升级事件总和
	UpgradeFailed int64 // 升级失败总和
	Apps          int64 // 应用行数总和
}

// SumInstallations 汇总全部实例的事件计数。
func (r *Repo) SumInstallations() (*SumInstallation, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	out := &SumInstallation{}
	err = dbx.Model(&statdata.Installation{}).Select(
		`COALESCE(SUM(install_count),0) AS installs,
		 COALESCE(SUM(upgrade_count),0) AS upgrades,
		 COALESCE(SUM(upgrade_failed_count),0) AS upgrade_failed,
		 COALESCE(SUM(app_count),0) AS apps`).Scan(out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CountActiveInstallations 最近 since 秒内有上报的实例数。
func (r *Repo) CountActiveInstallations(since uint) (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&statdata.Installation{}).Where(`last_seen >= ?`, since).Count(&total).Error
	return total, err
}
