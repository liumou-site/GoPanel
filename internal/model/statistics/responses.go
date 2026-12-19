// responses.go 安装统计域的读操作响应体（公共统计页 / 应用排序接口出参）。
//
// 公共接口刻意不返回安装 ID、IP、最近上报时间等可识别单台实例的字段：
// 统计页是公开页面，聚合结果足够回答「有多少人在用、哪些应用最受欢迎」。
package statistics

// Overview 统计概览（公共页顶部数字卡 + 主程序应用商店页排序依据）。
type Overview struct {
	// TotalInstalls 安装次数（安装事件总数）
	TotalInstalls int64 `json:"total_installs"`
	// TotalInstances 去重后的实例数（安装 ID 去重）
	TotalInstances int64 `json:"total_instances"`
	// TotalUpgrades 升级次数（版本变化事件总数）
	TotalUpgrades int64 `json:"total_upgrades"`
	// UpgradeFailed 升级失败次数
	UpgradeFailed int64 `json:"upgrade_failed"`
	// ActiveInstances 最近 30 天有上报的实例数
	ActiveInstances int64 `json:"active_instances"`
	// TotalApps 应用安装次数总和（各行实例的应用数之和）
	TotalApps int64 `json:"total_apps"`
	// UpdatedAt 统计生成时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// RankPage 分页排行结果（versions / archs / apps 的完整查询形态）。
// 主页取第一页（page_size=10）即 Top 10；翻页可完整遍历全部聚合行。
type RankPage[T any] struct {
	// List 当前页数据
	List []T `json:"list"`
	// Total 总条数（聚合后的组数，不是事件行数）
	Total int64 `json:"total"`
	// Page 当前页码（从 1 开始）
	Page int `json:"page"`
	// PageSize 每页条数
	PageSize int `json:"page_size"`
}

// VersionRank 版本号分布条目。
type VersionRank struct {
	// Version 版本号
	Version string `json:"version"`
	// Channel 版本类型（stable / dev）
	Channel string `json:"channel"`
	// Instances 该版本上的实例数
	Instances int64 `json:"instances"`
}

// ArchRank 架构分布条目。
type ArchRank struct {
	// Arch CPU 架构
	Arch string `json:"arch"`
	// Instances 该架构上的实例数
	Instances int64 `json:"instances"`
}

// AppRank 应用安装次数排行条目。
type AppRank struct {
	// Ident 应用标识
	Ident string `json:"ident"`
	// Name 应用展示名
	Name string `json:"name"`
	// RepoKey 所属仓库源唯一 key
	RepoKey string `json:"repo_key"`
	// Installs 安装次数（装着该应用的实例数）
	Installs int64 `json:"installs"`
	// LatestVersion 该应用被上报的最新版本（按上报时间取最新一行）
	LatestVersion string `json:"latest_version"`
}

// TrendPoint 最近 30 天新增安装趋势的一个点。
type TrendPoint struct {
	// Date 日期（YYYY-MM-DD，统计端本地时区）
	Date string `json:"date"`
	// Installs 当天新增安装实例数
	Installs int64 `json:"installs"`
}

// RepoMetricPoint 仓库收藏 / Fork 趋势的一个点（累计值）。
type RepoMetricPoint struct {
	// Date 日期（YYYY-MM-DD，统计端本地时区）
	Date string `json:"date"`
	// Stars 收藏（Star）累计数
	Stars int `json:"stars"`
	// Forks Fork 累计数
	Forks int `json:"forks"`
}

// RepoStats 单个代码托管平台仓库的收藏 / Fork / 提交次数当前值与趋势。
type RepoStats struct {
	// Platform 平台标识（cnb / github）
	Platform string `json:"platform"`
	// Repo 仓库标识（owner/repo）
	Repo string `json:"repo"`
	// RepoURL 仓库主页地址
	RepoURL string `json:"repo_url"`
	// Stars 最新收藏（Star）数
	Stars int `json:"stars"`
	// Forks 最新 Fork 数
	Forks int `json:"forks"`
	// Commits 默认分支当前提交总数
	Commits int `json:"commits"`
	// UpdatedAt 最近一次成功采集时间（Unix 秒，0=尚未采集）
	UpdatedAt int64 `json:"updated_at"`
	// Trend 最近 N 天趋势（缺失日期沿用上一个已知值）
	Trend []RepoMetricPoint `json:"trend"`
}

// ReportResult 上报结果（主程序据此判断统计端是否可用，无需展示给用户）。
type ReportResult struct {
	// Accepted 是否接收成功
	Accepted bool `json:"accepted"`
	// InstallID 统计端确认的安装 ID（回显，便于主程序核对）
	InstallID string `json:"install_id"`
	// Event 统计端判定的事件类型（主程序上报的可能只是 heartbeat，由统计端升级为 install / upgrade）
	Event string `json:"event"`
}
