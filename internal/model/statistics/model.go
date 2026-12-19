// model.go 安装统计域的落库实体与领域方法。
//
// 统计端（statistics.gopanel.liumou.site）只有三种表：
//   - Installation 一条安装记录 = 一台实例（安装 ID 由主程序首次运行生成并持久化），
//     安装次数 / 升级次数 / 最近版本 / 应用维度计数都挂在它身上；
//   - AppInstall 每台实例的每个应用一行（应用安装次数排行的数据来源）；
//   - Notice 公共统计页的公告位（统计端没有管理后台，公告直接改库）。
//
// 统计端**没有管理员账号**：写数据的唯一入口是上报 API（安装 ID 做幂等键），
// 读数据的唯一入口是公共接口（只读聚合结果，不暴露安装 ID / IP 等实例信息）。
package statistics

import "strings"

// Installation 单台 GoPanel 实例的安装记录（幂等键 = 安装 ID）。
type Installation struct {
	Id                 uint   `gorm:"primaryKey;column:id" json:"id"`                                    // 主键ID
	InstallID          string `gorm:"column:install_id;size:64;uniqueIndex" json:"install_id"`           // 安装 ID（主程序首次运行生成，全局唯一）
	AppKey             string `gorm:"column:app_key;size:64;index" json:"app_key"`                       // 产品键（默认 gopanel，预留多产品统计）
	Version            string `gorm:"column:version;size:64;index" json:"version"`                       // 最近一次上报的版本号
	Channel            string `gorm:"column:channel;size:32;index" json:"channel"`                       // 版本类型：stable / dev
	OS                 string `gorm:"column:os;size:32" json:"os"`                                       // 操作系统（linux / windows / darwin）
	Arch               string `gorm:"column:arch;size:32;index" json:"arch"`                             // CPU 架构（amd64 / arm64 / arm）
	Package            string `gorm:"column:package;size:32" json:"package"`                             // 发行包标识（free / pro）
	FirstVersion       string `gorm:"column:first_version;size:64" json:"first_version"`                 // 首次上报时的版本号（升级次数据此推算）
	InstallCount       int    `gorm:"column:install_count;default:1" json:"install_count"`               // 安装事件计数（重复上报已存在的安装时 +1）
	UpgradeCount       int    `gorm:"column:upgrade_count;default:0" json:"upgrade_count"`               // 升级事件计数（版本号变化时 +1）
	UpgradeFailedCount int    `gorm:"column:upgrade_failed_count;default:0" json:"upgrade_failed_count"` // 升级失败计数
	AppCount           uint   `gorm:"column:app_count;default:0" json:"app_count"`                       // 该实例当前已安装应用数
	LastIP             string `gorm:"column:last_ip;size:64" json:"-"`                                   // 最近一次上报来源 IP（不对外输出）
	FirstAt            uint   `gorm:"column:first_at;index" json:"first_at"`                             // 首次上报时间（Unix 秒）
	LastSeen           uint   `gorm:"column:last_seen;index" json:"last_seen"`                           // 最近一次上报时间（Unix 秒）
	Created            uint   `gorm:"column:created" json:"-"`                                           // 创建时间（Unix 秒）
	Updated            uint   `gorm:"column:updated" json:"-"`                                           // 修改时间（Unix 秒）
}

// TableName 表名
func (Installation) TableName() string { return `stat_installation` }

// AppInstall 实例维度上的应用安装记录（应用安装次数的数据来源）。
// 一个 (app_ident, install_id) 只有一行：重复上报只更新版本与时间，
// 应用安装次数 = 该应用的行数（= 有多少台实例装着它）。
type AppInstall struct {
	Id        uint   `gorm:"primaryKey;column:id" json:"id"`                                                    // 主键ID
	AppIdent  string `gorm:"column:app_ident;size:160;index;uniqueIndex:idx_stat_app_install" json:"app_ident"` // 应用标识（商店 ident，已规范化为小写）
	AppName   string `gorm:"column:app_name;size:160" json:"app_name"`                                          // 应用展示名（最近一次上报）
	RepoKey   string `gorm:"column:repo_key;size:120" json:"repo_key"`                                          // 所属仓库源唯一 key
	Version   string `gorm:"column:version;size:64" json:"version"`                                             // 该实例安装的应用版本
	InstallID string `gorm:"column:install_id;size:64;uniqueIndex:idx_stat_app_install" json:"install_id"`      // 安装 ID（与应用标识联合唯一）
	Installed uint   `gorm:"column:installed;index" json:"installed"`                                           // 首次上报安装时间（Unix 秒）
	Updated   uint   `gorm:"column:updated" json:"updated"`                                                     // 最近一次上报时间（Unix 秒）
}

// TableName 表名
func (AppInstall) TableName() string { return `stat_app_install` }

// Notice 公共统计页公告位（统计端无管理后台，内容直接改库）。
type Notice struct {
	Id      uint   `gorm:"primaryKey;column:id" json:"id"`         // 主键ID
	Content string `gorm:"column:content;size:500" json:"content"` // 公告正文（纯文本）
	Enabled string `gorm:"column:enabled;size:10" json:"enabled"`  // 1=展示 0=隐藏
	Sort    uint   `gorm:"column:sort;index" json:"sort"`          // 排序（越小越靠前）
	Created uint   `gorm:"column:created" json:"created"`          // 创建时间（Unix 秒）
	Updated uint   `gorm:"column:updated" json:"updated"`          // 更新时间（Unix 秒）
}

// TableName 表名
func (Notice) TableName() string { return `stat_notice` }

// RepoMetric 代码托管平台仓库的每日指标快照（收藏 / Fork / 提交次数累计数）。
// 一个 (platform, repo, date) 只有一行：后台采集每小时刷新当天快照，
// 趋势按日取快照并在缺失日期沿用上一个已知值。
type RepoMetric struct {
	Id       uint   `gorm:"primaryKey;column:id" json:"id"`                                                                       // 主键ID
	Platform string `gorm:"column:platform;size:32;uniqueIndex:idx_stat_repo_metric_key" json:"platform"`                         // 平台标识（cnb / github）
	Repo     string `gorm:"column:repo;size:160;uniqueIndex:idx_stat_repo_metric_key" json:"repo"`                                // 仓库标识（owner/repo）
	Date     string `gorm:"column:date;size:10;uniqueIndex:idx_stat_repo_metric_key;index:idx_stat_repo_metric_date" json:"date"` // 快照日期（YYYY-MM-DD，统计端本地时区）
	Stars    int    `gorm:"column:stars;default:0" json:"stars"`                                                                  // 收藏（Star）累计数
	Forks    int    `gorm:"column:forks;default:0" json:"forks"`                                                                  // Fork 累计数
	Commits  int    `gorm:"column:commits;default:0" json:"commits"`                                                              // 默认分支提交总数
	Updated  uint   `gorm:"column:updated" json:"updated"`                                                                        // 最近一次采集时间（Unix 秒）
}

// TableName 表名
func (RepoMetric) TableName() string { return `stat_repo_metric` }

// NormalizeAppIdent 规范化应用标识（统计端与应用商店页共用的比较口径）。
func NormalizeAppIdent(ident string) string {
	return strings.ToLower(strings.TrimSpace(ident))
}
