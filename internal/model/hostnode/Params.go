// Params.go 主机节点域的查询参数与回写参数。
package hostnode

// QueryRequest 节点查询参数
type QueryRequest struct {
	Uuid   *string `json:"uuid" form:"uuid"`     // UUID
	Name   *string `json:"name" form:"name"`     // 名称
	Status *string `json:"status" form:"status"` // 状态

	LikeName string `json:"like_name" form:"like_name"` // 模糊名
	Page     int    `json:"page" form:"page"`           // 页
	Size     int    `json:"size" form:"size"`           // 大小
}

// Normalize 规范化分页参数
func (q *QueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size == 0 {
		q.Size = 20
	}
}

// StatusUpdate 节点状态回写参数（repository.UpdateStatus 使用）
type StatusUpdate struct {
	Uuid        string // UUID
	Status      string // online / offline
	Version     string // 版本
	OS          string // OS
	Arch        string // Arch
	LastCheckAt uint   // 最近检测时间（Unix 秒）
}
