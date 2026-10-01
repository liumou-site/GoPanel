// Responses.go 上游域的读操作响应体（出参）。
package upstream

// CreateResult 新增上游响应。
type CreateResult struct {
	ID uint `json:"id"` // ID
}

// NodeCreateResult 新增上游节点响应。
type NodeCreateResult struct {
	ID uint `json:"id"` // ID
}

// DeleteResult 删除上游响应（返回被解绑的下游数量）。
type DeleteResult struct {
	Unbound int64 `json:"unbound"` // 解绑数
}
