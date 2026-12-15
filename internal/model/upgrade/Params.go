// Params.go 软件升级域的内部传参（函数之间调用使用）。
package upgrade

// Progress 升级进度（前端轮询展示）。
type Progress struct {
	Status    string `json:"status"`     // idle / downloading / downloaded / replacing / done / error
	Message   string `json:"message"`    // 当前状态文案
	Percent   int    `json:"percent"`    // 进度百分比（0-100）
	Current   int64  `json:"current"`    // 已下载字节
	Total     int64  `json:"total"`      // 总字节（未知时为 0）
	Active    bool   `json:"active"`     // 是否有升级任务正在执行
	UpdatedAt int64  `json:"updated_at"` // 状态更新时间（Unix 秒）
}

// RecordParams 写入一条升级记录所需的字段。
type RecordParams struct {
	Action    string `json:"action"`     // 动作标识
	Source    string `json:"source"`     // 触发来源
	ToVersion string `json:"to_version"` // 目标版本（未知为空串）
	Success   bool   `json:"success"`    // 是否成功
	Message   string `json:"message"`    // 结果说明
}
