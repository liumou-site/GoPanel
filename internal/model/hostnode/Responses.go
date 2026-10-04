// Responses.go 主机节点域的读操作响应体（出参）。
package hostnode

// CreateResult 新增主机节点响应。
type CreateResult struct {
	Uuid string `json:"uuid"` // UUID
}

// StatusResult 主机节点在线状态响应。
type StatusResult struct {
	Status string `json:"status"` // online / offline
}

// View 主机节点视图（不含令牌明文）。
// 凭据字段不参与响应：仅以 HasToken 告知调用方「是否已配置」。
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
	HasToken    bool   `json:"has_token"`     // 是否已配置节点令牌
	Created     uint   `json:"created"`       // 创建时间（Unix 秒）
	Updated     uint   `json:"updated"`       // 更新时间（Unix 秒）
}

// NewView 由实体构建视图（令牌不进视图）。
func NewView(m *HostNode) *View {
	if m == nil {
		return nil
	}
	return &View{
		Uuid:        m.Uuid,
		Name:        m.Name,
		Address:     m.Address,
		Status:      m.Status,
		Version:     m.Version,
		OS:          m.OS,
		Arch:        m.Arch,
		LastCheckAt: m.LastCheckAt,
		Remark:      m.Remark,
		HasToken:    m.Token != ``,
		Created:     m.Created,
		Updated:     m.Updated,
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
