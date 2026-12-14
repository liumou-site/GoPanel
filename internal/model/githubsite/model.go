// model.go GitHub 加速站点（自定义镜像站）的落库实体与领域方法。
//
// 内置镜像来自 config 默认清单，动态节点来自公开节点 API（两者都不落库）；
// 本表只存用户手工添加的自定义站点，并承载健康检测状态与故障冷却字段，
// 供下载链路做「探测离线跳过 + 失败冷却 + 半开恢复」。
package githubsite

import "strings"

// 在线状态取值（与 upstream.Node 的 on/off/unknown 口径一致）。
const (
	OnlineOn      = `on`
	OnlineOff     = `off`
	OnlineUnknown = `unknown`
)

// 站点来源（统一站点视图用）。
const (
	SourceBuiltin = `builtin`
	SourceDynamic = `dynamic`
	SourceCustom  = `custom`
)

// 默认健康参数（也可被 settings 里的阈值覆盖）。
const (
	DefaultMaxFails      = 2
	DefaultCooldownSecs  = 300
	DefaultProbeInterval = 15
)

// Site 自定义 GitHub 加速站点。
type Site struct {
	Id            uint   `gorm:"primaryKey;column:id" json:"id"`                   // 主键ID
	Uuid          string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid"`      // 全局标识（UUIDv7）
	Name          string `gorm:"column:name;size:100" json:"name"`                 // 站点名称（唯一）
	Prefix        string `gorm:"column:prefix;size:200;uniqueIndex" json:"prefix"` // 加速前缀（https://host[:port]/）
	Enabled       bool   `gorm:"column:enabled" json:"enabled"`                    // 是否参与下载候选
	Online        string `gorm:"column:online;size:10" json:"online"`              // 在线状态（on/off/unknown）
	FailCount     int    `gorm:"column:fail_count" json:"fail_count"`              // 连续下载失败次数
	LastCheckAt   uint   `gorm:"column:last_check_at" json:"last_check_at"`        // 最近健康检测时间（Unix 秒）
	CooldownUntil uint   `gorm:"column:cooldown_until" json:"cooldown_until"`      // 冷却截止时间（Unix 秒）
	Created       uint   `gorm:"column:created" json:"created"`                    // 创建时间（Unix 秒）
	Updated       uint   `gorm:"column:updated" json:"updated"`                    // 更新时间（Unix 秒）
}

// TableName 表名
func (Site) TableName() string { return `github_accel_site` }

// ApplyDefaults 新建站点时的业务默认值规范化
func (m *Site) ApplyDefaults() {
	if strings.Compare(m.Online, ``) == 0 {
		m.Online = OnlineUnknown
	}
}

// InCooldown 判断站点当前是否处于故障冷却期。
func (m *Site) InCooldown(now uint) bool {
	return m.CooldownUntil > now && m.CooldownUntil != 0
}

// Available 判断站点是否可作为下载候选：启用且未在冷却期内。
func (m *Site) Available(now uint) bool {
	return m.Enabled && !m.InCooldown(now)
}

// AccelSiteCreatedResponse 自定义加速站点创建响应。
type AccelSiteCreatedResponse struct {
	Uuid string `json:"uuid"` // 新站点 UUID
}
