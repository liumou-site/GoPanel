// Upgrade.go nodeagent 域的升级协议模型（子节点自报 + 主节点下发指令）。
//
// 升级的实际执行完全在子节点侧（复用面板自身的 internal/service/upgrade）：
// 主节点只负责「问状态」与「下指令」，不传输升级包——节点自己按自己的更新通道、
// 代理配置与制品源下载，与「人在节点上点升级」完全等价。
package nodeagent

// UpgradeRequest 主节点下发升级指令的请求体。
type UpgradeRequest struct {
	// Restart 下载完成后是否自动重启生效。
	// 缺省 false（只下载到待替换位置）——重启会让节点短暂不可用，
	// 必须由调用方显式要求。
	Restart bool `json:"restart"`
}

// UpgradeView 子节点自报的升级状态。
type UpgradeView struct {
	CurrentVersion string `json:"current_version"` // 当前版本
	LatestVersion  string `json:"latest_version"`  // 最新可用版本（取不到时为空）
	HasUpdate      bool   `json:"has_update"`      // 是否有新版本（含被忽略的）
	Ignored        bool   `json:"ignored"`         // 该版本是否被本机忽略
	Upgradable     bool   `json:"upgradable"`      // 是否可一键升级（三条件见 model/hostnode/Upgrade.go）
	Method         string `json:"method"`          // 更新方式：binary / docker / manual
	Message        string `json:"message"`         // 面向主节点的说明文案
	Channel        string `json:"channel"`         // 更新通道：stable / dev
	Restartable    bool   `json:"restartable"`     // 是否支持进程内自重启
	Pending        bool   `json:"pending"`         // 是否已有待生效的升级包
	Running        bool   `json:"running"`         // 是否有升级任务正在执行
	CheckedAt      int64  `json:"checked_at"`      // 本次检查时间（Unix 秒）
}
