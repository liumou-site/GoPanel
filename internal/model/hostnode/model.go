// model.go 主机节点域的实体模型与领域默认值/规范化逻辑。
//
// 领域说明：多主机节点（受管主机上运行同版 GoPanel，作为 agent 接受主节点管理）。
// 主节点通过 Address 调用节点的 /api/agent/* 接口（X-Node-Token 认证），
// 实现状态监控、配置推送与资源接口反代（详见 docs/node-agent.md）。
//
// 本包是「主节点侧」的模型；子节点侧的协议模型见 internal/model/nodeagent。
package hostnode

// 节点在线状态取值。
const (
	StatusOnline  = `online`
	StatusOffline = `offline`
	StatusUnknown = `unknown`
)

// HostNode 多主机节点（表 host_node）。
type HostNode struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                       // 主键ID
	Uuid        string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`        // 全局标识（UUIDv7）
	Name        string `gorm:"column:name;size:100" json:"name" xml:"name"`                   // 名称
	Address     string `gorm:"column:address;size:255" json:"address" xml:"address"`          // 形如 http://10.0.0.2:12395
	Token       string `gorm:"column:token;size:128" json:"token" xml:"token"`                // 节点令牌（主节点下发，随 /agent/* 的 X-Node-Token 头校验）
	Status      string `gorm:"column:status;size:10" json:"status" xml:"status"`              // online / offline / unknown
	Version     string `gorm:"column:version;size:50" json:"version" xml:"version"`           // 版本
	OS          string `gorm:"column:os;size:30" json:"os" xml:"os"`                          // OS
	Arch        string `gorm:"column:arch;size:30" json:"arch" xml:"arch"`                    // Arch
	LastCheckAt uint   `gorm:"column:last_check_at" json:"last_check_at" xml:"last_check_at"` // 最近检测时间（Unix 秒）
	Remark      string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`             // 备注
	// 升级状态（由「检查更新」按需拉取并缓存，不随每轮探测更新）：
	// 最新版本与可升级性都来自节点自报——节点自己的更新通道 / 忽略清单 /
	// 是否有可用附件只有它自己清楚，主节点只做透传与聚合。
	LatestVersion  string `gorm:"column:latest_version;size:50" json:"latest_version" xml:"latest_version"` // 节点自报的最新可用版本
	Upgradable     bool   `gorm:"column:upgradable" json:"upgradable" xml:"upgradable"`                     // 是否可自动升级
	UpgradeCheckAt uint   `gorm:"column:upgrade_check_at" json:"upgrade_check_at" xml:"upgrade_check_at"`   // 最近一次升级检查时间（Unix 秒）
	Created        uint   `gorm:"column:created" json:"created" xml:"created"`                              // 创建时间（Unix 秒）
	Updated        uint   `gorm:"column:updated" json:"updated" xml:"updated"`                              // 更新时间（Unix 秒）
}

// TableName 表名
func (HostNode) TableName() string { return `host_node` }

// ApplyDefaults 新建节点时的默认值规范化
func (m *HostNode) ApplyDefaults() {
	if len(m.Status) == 0 {
		m.Status = StatusUnknown
	}
	if len(m.Address) > 0 && !stringsHasPrefix(m.Address, `http://`, `https://`) {
		m.Address = `http://` + m.Address
	}
}

// stringsHasPrefix 小工具：判断 s 是否以任一前缀开头
func stringsHasPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if len(s) >= len(p) && s[:len(p)] == p {
			return true
		}
	}
	return false
}
