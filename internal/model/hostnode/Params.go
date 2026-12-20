// Params.go 主机节点域的查询参数与回写参数。
package hostnode

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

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
	q.Size = pagination.ClampSize(q.Size, 20)
}

// AgentRequest 一次节点 agent 调用的参数（service.hostnode.doAgent 使用）。
//
// 封装成结构体的原因：探测、采样、配置推送、升级共用同一条「带令牌访问
// /api/agent/*」的链路，参数一多就容易在调用处把方法名、路径、信封解包目标
// 写串行；集中成一个具名结构体后，每个字段的语义只有一处定义。
type AgentRequest struct {
	Node   *HostNode // 目标节点（地址 + 令牌密文）
	Method string    // HTTP 方法
	Path   string    // agent 侧路径（形如 /status，不含 /api/agent 前缀）
	// Payload 请求体（nil 表示无体）；会按 JSON 编码。
	Payload any
	// Out 响应信封中的 data 解包目标（nil 表示忽略响应体）。
	Out any
	// WrapUnreachable 网络失败与非 200 是否包装为「节点不可达」：
	// 探测需要据此判离线，指令下发则需要知道具体失败原因。
	WrapUnreachable bool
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
