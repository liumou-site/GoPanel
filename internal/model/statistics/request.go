// request.go 安装统计域的写操作请求体（上报接口入参）。
//
// 上报由主程序自动发起（默认开启数据共享，可在「系统设置 → 数据共享」关闭）：
// 只上报版本号、架构、发行包、已安装应用清单这类**不涉及隐私**的事实，
// 不采集站点域名 / 用户数据 / 配置内容；安装 ID 是随机 UUID，与主机无关。
package statistics

// ReportRequest 一次上报的全部内容（安装 / 升级 / 应用清单）。
type ReportRequest struct {
	// InstallID 安装 ID（主程序首次运行生成的随机 UUID，重启不变；统计端据此幂等）
	InstallID string `json:"install_id" binding:"required,max=64"`
	// AppKey 产品键（默认 gopanel，预留多产品共用统计端）
	AppKey string `json:"app_key"`
	// Event 事件类型：install（首次安装）/ upgrade（版本变化）/ heartbeat（心跳）
	Event string `json:"event"`
	// Version 当前版本号
	Version string `json:"version"`
	// Channel 版本类型：stable / dev
	Channel string `json:"channel"`
	// OS 操作系统（runtime.GOOS）
	OS string `json:"os"`
	// Arch CPU 架构（runtime.GOARCH）
	Arch string `json:"arch"`
	// Package 发行包标识（free / pro）
	Package string `json:"package"`
	// UpgradeFailed 本次升级是否失败（失败也上报，统计端单独计数）
	UpgradeFailed bool `json:"upgrade_failed"`
	// Apps 该实例当前已安装的应用清单
	Apps []ReportApp `json:"apps"`
}

// ReportApp 上报的应用条目（只含标识与版本，不含安装目录等本机信息）。
type ReportApp struct {
	// Ident 应用标识（商店 ident）
	Ident string `json:"ident"`
	// Name 应用展示名
	Name string `json:"name"`
	// RepoKey 所属仓库源唯一 key
	RepoKey string `json:"repo_key"`
	// Version 已安装版本
	Version string `json:"version"`
}

// 上报事件类型
const (
	// EventInstall 首次安装（统计端首次见到该 InstallID）
	EventInstall = `install`
	// EventUpgrade 版本发生变化
	EventUpgrade = `upgrade`
	// EventHeartbeat 心跳（仅刷新最近活跃时间）
	EventHeartbeat = `heartbeat`
)
