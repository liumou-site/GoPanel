// params.go 备份中心跨层调用的参数结构体（满足单函数 ≤4 参数规范）。
package backup

// UpdateRunStateParams 计划执行结果回写参数。
type UpdateRunStateParams struct {
	ID        uint   // 计划 ID
	LastRunAt uint   // 本次执行开始时间（Unix 秒）
	Status    string // 执行结果状态
	Message   string // 结果说明
	NextRunAt uint   // 下次执行时间（解析失败为 0）
}
