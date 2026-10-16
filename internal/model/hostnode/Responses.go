// Responses.go 主机节点域的读操作响应体（出参）。
package hostnode

// TokenResult 节点令牌签发响应（签发注册命令 / 重置令牌，明文只返回一次）。
//
// Token 是接入令牌的**唯一一次明文下发**：主节点仅存密文，
// 签发后无法再次读取，遗失只能重新签发（注册命令可重签；
// 已注册节点走 ResetToken，旧令牌立即失效）。
type TokenResult struct {
	Token string `json:"token"` // 节点接入令牌（明文，仅此一次返回）
}

// RegisterResult 节点自助注册结果（由节点注册动作触发，主节点不回写任何人工输入）。
type RegisterResult struct {
	Uuid string `json:"uuid"` // 注册成功创建（或刷新）的节点 UUID
	Name string `json:"name"` // 最终生效的节点名（重名时自动加序号）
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
	// 升级状态：由「检查更新」按需刷新（见 UpgradeCheckAt 判断是否为未检查）
	LatestVersion  string `json:"latest_version"`   // 节点自报的最新可用版本
	Upgradable     bool   `json:"upgradable"`       // 是否可自动升级
	UpgradeCheckAt uint   `json:"upgrade_check_at"` // 最近一次升级检查时间（Unix 秒，0=未检查）
	Created        uint   `json:"created"`          // 创建时间（Unix 秒）
	Updated        uint   `json:"updated"`          // 更新时间（Unix 秒）
}

// NewView 由实体构建视图（令牌不进视图）。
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
		HasToken:       m.Token != ``,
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
