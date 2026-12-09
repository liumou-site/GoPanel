// Responses.go 主机节点域的读操作响应体（出参）。
package hostnode

import "strings"

// ApplyResult 接入申请受理结果（POST /api/agent/apply 响应）。
type ApplyResult struct {
	Uuid   string `json:"uuid"`   // 申请 ID（子节点凭它 + secret 轮询审批结果）
	Status string `json:"status"` // pending / approved / rejected
}

// ApplyStatusView 申请状态查询结果（GET /api/agent/apply/:id）。
//
// ApiKey 只在「审批通过后第一次领取」时非空：主节点库中只有密文，
// 明文下发一次即标记已领取，之后只能由管理员删除节点重新接入。
type ApplyStatusView struct {
	Uuid     string `json:"uuid"`      // 申请 ID
	Status   string `json:"status"`    // pending / approved / rejected
	NodeUuid string `json:"node_uuid"` // 审批通过后的节点 UUID（与 API Key 绑定）
	Name     string `json:"name"`      // 主节点分配的节点名
	ApiKey   string `json:"api_key"`   // 专属 API Key 明文（仅首次领取返回）
	Remark   string `json:"remark"`    // 备注（拒绝原因等）
}

// ApproveResult 审批通过结果（主节点侧响应，不含任何凭据明文）。
type ApproveResult struct {
	Uuid string `json:"uuid"` // 新建（或复用）的节点 UUID
	Name string `json:"name"` // 节点名
}

// ApplyView 接入申请视图（主节点管理页列表）。
type ApplyView struct {
	Uuid        string `json:"uuid"`         // 申请 ID
	RequestId   string `json:"request_id"`   // 子节点幂等键
	Hostname    string `json:"hostname"`     // 节点主机名
	Address     string `json:"address"`      // 节点自报地址
	Version     string `json:"version"`      // 节点版本
	OS          string `json:"os"`           // 节点操作系统
	Arch        string `json:"arch"`         // 节点架构
	Status      string `json:"status"`       // pending / approved / rejected
	NodeUuid    string `json:"node_uuid"`    // 审批通过后绑定的节点
	DeliveredAt uint   `json:"delivered_at"` // API Key 领取时间（0=未领取）
	Remark      string `json:"remark"`       // 备注
	Created     uint   `json:"created"`      // 创建时间（Unix 秒）
	Updated     uint   `json:"updated"`      // 更新时间（Unix 秒）
}

// NewApplyView 由实体构建申请视图。
func NewApplyView(m *NodeApply) *ApplyView {
	if m == nil {
		return nil
	}
	return &ApplyView{
		Uuid:        m.Uuid,
		RequestId:   m.RequestId,
		Hostname:    m.Hostname,
		Address:     m.Address,
		Version:     m.Version,
		OS:          m.OS,
		Arch:        m.Arch,
		Status:      m.Status,
		NodeUuid:    m.NodeUuid,
		DeliveredAt: m.DeliveredAt,
		Remark:      m.Remark,
		Created:     m.Created,
		Updated:     m.Updated,
	}
}

// NewApplyViews 批量构建申请视图。
func NewApplyViews(rows []*NodeApply) []*ApplyView {
	views := make([]*ApplyView, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewApplyView(row))
	}
	return views
}

// StatusResult 主机节点在线状态响应。
type StatusResult struct {
	Status string `json:"status"` // online / offline
}

// View 主机节点视图（不含凭据明文）。
// 凭据字段不参与响应：仅以 HasAPIKey 告知调用方「是否已下发」。
type View struct {
	Uuid        string `json:"uuid"`          // 全局标识
	Name        string `json:"name"`          // 名称
	Address     string `json:"address"`       // 形如 http://10.0.0.2:12395
	Status      string `json:"status"`        // online / offline / unknown
	Version     string `json:"version"`       // 版本
	OS          string `json:"os"`            // OS
	Arch        string `json:"arch"`          // Arch
	LastCheckAt uint   `json:"last_check_at"` // 最近检测时间（Unix 秒）
	Remark      string `json:"remark"`        // 备注
	HasAPIKey   bool   `json:"has_api_key"`   // 是否已下发专属 API Key
	// 升级状态：由「检查更新」按需刷新（见 UpgradeCheckAt 判断是否为未检查）
	LatestVersion  string `json:"latest_version"`   // 节点自报的最新可用版本
	Upgradable     bool   `json:"upgradable"`       // 是否可自动升级
	UpgradeCheckAt uint   `json:"upgrade_check_at"` // 最近一次升级检查时间（Unix 秒，0=未检查）
	Created        uint   `json:"created"`          // 创建时间（Unix 秒）
	Updated        uint   `json:"updated"`          // 更新时间（Unix 秒）
}

// NewView 由实体构建视图（凭据不进视图）。
func NewView(m *HostNode) *View {
	if m == nil {
		return nil
	}
	return &View{
		Uuid:           m.Uuid,
		Name:           m.Name,
		Address:        m.Address,
		Status:         m.Status,
		Version:        m.Version,
		OS:             m.OS,
		Arch:           m.Arch,
		LastCheckAt:    m.LastCheckAt,
		Remark:         m.Remark,
		HasAPIKey:      strings.Compare(m.ApiKey, ``) != 0,
		LatestVersion:  m.LatestVersion,
		Upgradable:     m.Upgradable,
		UpgradeCheckAt: m.UpgradeCheckAt,
		Created:        m.Created,
		Updated:        m.Updated,
	}
}

// NewViews 批量构建视图。
func NewViews(rows []*HostNode) []*View {
	views := make([]*View, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewView(row))
	}
	return views
}
