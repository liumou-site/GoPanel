// settings.go 面板侧「数据共享」设置的领域结构体。
//
// 主程序默认开启数据共享：只上报版本号、架构、发行包与已安装应用清单，
// 不采集站点域名 / 用户数据 / 配置内容。管理员可在「系统设置 → 数据共享」关闭。
package datashare

// Settings 数据共享设置（保存于 KV `system.datashare`）。
type Settings struct {
	// Share 是否参与数据共享（默认 true）
	Share bool `json:"share"`
	// RemoteURL 上报目标统计端地址（默认官方 https://statistics.gopanel.liumou.site）
	RemoteURL string `json:"remote_url"`
	// InstallID 本机安装 ID（随机 UUID，仅用于统计端去重；设置页只读展示）
	InstallID string `json:"install_id,omitempty"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveRequest 保存数据共享设置的请求体。
type SaveRequest struct {
	// Share 是否参与数据共享
	Share bool `json:"share"`
	// RemoteURL 上报目标统计端地址（留空回退官方地址）
	RemoteURL string `json:"remote_url"`
}

// Status 数据共享状态（设置页展示 + 应用商店排序可用性判断）。
type Status struct {
	// Share 是否参与数据共享
	Share bool `json:"share"`
	// RemoteURL 上报目标统计端地址
	RemoteURL string `json:"remote_url"`
	// InstallID 本机安装 ID（只读；统计端据此去重，与主机名 / IP 无关）
	InstallID string `json:"install_id"`
	// Enabled 数据共享是否真的在生效（关闭时上报线程不启动）
	Enabled bool `json:"enabled"`
	// LastReportAt 最近一次上报成功时间（Unix 秒，0=尚未上报成功）
	LastReportAt int64 `json:"last_report_at"`
	// LastError 最近一次上报失败原因（空表示无错误）
	LastError string `json:"last_error"`
	// RankEnabled 应用商店是否已接上安装次数排序（统计端可达且已拿到数据）
	RankEnabled bool `json:"rank_enabled"`
}
