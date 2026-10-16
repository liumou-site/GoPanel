// Upgrade.go 节点 agent 升级的状态视图与批量操作结果。
//
// 判定口径（升级是重操作，必须能解释「为什么不能升」）：
//
//	upgradable = has_update && !ignored && method != manual
//
// 三个条件缺一不可：没有新版本、版本被节点侧忽略（用户意图）、或者没有可用
// 附件（只能手工下载）——任一情况下都不该允许一键升级。
// 判定在**节点侧**完成：更新通道、忽略清单、附件形态只有节点自己清楚。
package hostnode

// UpgradeView 单个节点的升级状态。
//
// 节点自报字段原样透传，主节点只补上「这台是谁」与「什么时候问的」。
type UpgradeView struct {
	Uuid string `json:"uuid"` // 节点 UUID
	Name string `json:"name"` // 节点名称

	CurrentVersion string `json:"current_version"` // 节点当前版本
	LatestVersion  string `json:"latest_version"`  // 节点自报的最新可用版本（取不到时为空）
	HasUpdate      bool   `json:"has_update"`      // 是否有新版本（含被忽略的）
	Ignored        bool   `json:"ignored"`         // 该版本是否被节点侧忽略
	Upgradable     bool   `json:"upgradable"`      // 是否可一键升级
	Method         string `json:"method"`          // 节点更新方式：binary / docker / manual
	Message        string `json:"message"`         // 节点给出的提示文案（不可升级时为原因）
	Restartable    bool   `json:"restartable"`     // 节点是否支持进程内自重启
	Pending        bool   `json:"pending"`         // 节点上是否已有待生效的升级包
	Running        bool   `json:"running"`         // 节点上是否有升级任务正在执行

	CheckedAt uint `json:"checked_at"` // 本次检查时间（主节点侧，Unix 秒）
}

// UpgradeInput 批量升级 / 批量检查入参。
type UpgradeInput struct {
	Uuids []string `json:"uuids"` // 目标节点 UUID 列表；为空表示全部「在线且可升级」的节点
	// Restart 下载完成后是否自动重启生效。
	// 缺省 false（只下载）——重启会让节点短暂不可用，必须由调用方显式要求。
	Restart bool `json:"restart"`
}

// BatchUpgradeItem 批量操作中单个节点的结果。
type BatchUpgradeItem struct {
	Uuid    string `json:"uuid"`    // 节点 UUID
	Name    string `json:"name"`    // 节点名称
	Success bool   `json:"success"` // 是否受理/检查成功
	Message string `json:"message"` // 结果说明（失败原因原样带出）
}

// BatchUpgradeResult 批量检查 / 批量升级的汇总结果。
type BatchUpgradeResult struct {
	Total     int                `json:"total"`     // 参与节点数
	Succeeded int                `json:"succeeded"` // 成功数
	Failed    int                `json:"failed"`    // 失败数
	Items     []BatchUpgradeItem `json:"items"`     // 逐节点明细
}
