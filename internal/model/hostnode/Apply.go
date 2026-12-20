// Apply.go 节点接入申请模型（主节点侧）。
//
// 接入流程（申请-审批模型）：
//
//  1. 子节点在「本机接入」里只填主节点地址，本机生成 request_id + secret，
//     POST /api/agent/apply 提交申请（此刻它还没有任何凭据）；
//  2. 主节点管理员在「主机节点 - 待审批」里同意或拒绝；
//  3. 同意时主节点创建 host_node 并生成与该节点 UUID 绑定的 API Key，
//     子节点凭申请时长生成的 secret 轮询领取（明文只下发一次）。
//
// node_apply 行是「一张入场申请」，不是节点：未审批通过不会产生 host_node，
// 也不会下发任何可用的凭据。
package hostnode

import "cnb.cool/liumou178/GoPanel/internal/model/pagination"

// 接入申请状态。
const (
	ApplyPending  = `pending`  // 等待主节点审批
	ApplyApproved = `approved` // 已同意（API Key 可领取）
	ApplyRejected = `rejected` // 已拒绝
)

// NodeApply 节点接入申请（表 node_apply）。
type NodeApply struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                  // 主键ID
	Uuid        string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                   // 申请 ID（主节点生成，子节点凭它轮询）
	RequestId   string `gorm:"column:request_id;size:64;uniqueIndex" json:"request_id" xml:"request_id"` // 子节点生成的幂等键
	SecretHash  string `gorm:"column:secret_hash;size:64" json:"-" xml:"-"`                              // 申请凭据摘要（sha256，子节点持明文）
	Hostname    string `gorm:"column:hostname;size:100" json:"hostname" xml:"hostname"`                  // 节点主机名
	Address     string `gorm:"column:address;size:255" json:"address" xml:"address"`                     // 节点自报的访问地址
	Version     string `gorm:"column:version;size:50" json:"version" xml:"version"`                      // 节点版本
	OS          string `gorm:"column:os;size:30" json:"os" xml:"os"`                                     // 节点操作系统
	Arch        string `gorm:"column:arch;size:30" json:"arch" xml:"arch"`                               // 节点架构
	Status      string `gorm:"column:status;size:10" json:"status" xml:"status"`                         // pending / approved / rejected
	NodeUuid    string `gorm:"column:node_uuid;size:36" json:"node_uuid" xml:"node_uuid"`                // 审批通过后绑定的节点 UUID
	DeliveredAt uint   `gorm:"column:delivered_at" json:"delivered_at" xml:"delivered_at"`               // API Key 明文领取时间（0=未领取）
	Remark      string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`                        // 备注（拒绝原因等）
	Created     uint   `gorm:"column:created" json:"created" xml:"created"`                              // 创建时间（Unix 秒）
	Updated     uint   `gorm:"column:updated" json:"updated" xml:"updated"`                              // 更新时间（Unix 秒）
}

// TableName 表名
func (NodeApply) TableName() string { return `node_apply` }

// ApplyQuery 接入申请查询参数。
type ApplyQuery struct {
	Status string `json:"status" form:"status"` // 状态筛选（空=全部）
	Page   int    `json:"page" form:"page"`     // 页
	Size   int    `json:"size" form:"size"`     // 每页数量
}

// Normalize 规范化分页参数。
func (q *ApplyQuery) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
