// Responses.go 上游域的读操作响应体（出参）。
package upstream

import "cnb.cool/liumou178/GoPanel/internal/model/enum"

// CreateResult 新增上游响应。
type CreateResult struct {
	Uuid string `json:"uuid"` // UUID
}

// NodeCreateResult 新增上游节点响应。
type NodeCreateResult struct {
	Uuid string `json:"uuid"` // UUID
}

// DeleteResult 删除上游响应（返回被解绑的下游数量）。
type DeleteResult struct {
	Unbound int64 `json:"unbound"` // 解绑数
}

// ImportFailedRow 导入失败的行（CSV 行号 + 原因）。
type ImportFailedRow struct {
	Row    int    `json:"row"`    // CSV 行号（1 起，含表头行）
	Reason string `json:"reason"` // 失败原因
}

// ImportResult 上游/后端节点批量导入结果。
type ImportResult struct {
	Total   int               `json:"total"`   // 文件中的记录数（上游为组数，节点为节点数）
	Created int               `json:"created"` // 成功创建数
	Skipped int               `json:"skipped"` // 跳过数（同名已存在；仅上游导入使用）
	Updated int               `json:"updated"` // 覆盖更新数（同名已存在按文件内容回灌；仅节点导入使用）
	Failed  []ImportFailedRow `json:"failed"`  // 失败明细（行号 + 原因）
}

// NodeView 上游详情中的节点视图：节点资源字段 + 该绑定的权重/备用配置。
type NodeView struct {
	Node
	Weight int         `json:"weight"` // 绑定权重
	Backup enum.Switch `json:"backup"` // 是否备用节点
}
