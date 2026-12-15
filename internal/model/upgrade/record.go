// record.go 升级记录（表 upgrade_record）：升级关键动作的审计留痕与分页查询模型。
//
// 记录口径：只记「何时、哪个通道、从哪个版本、做了什么（动作）、谁触发（来源）、
// 结果如何」。下载 / 应用 / 回滚 / 看门狗自动回滚都会留痕，检查类动作（无副作用）
// 不记，避免列表被周期性检查刷屏。
package upgrade

// 动作标识
const (
	// RecordActionDownload 下载升级包（手动 / 闲时自动 / 命令行 / 子节点）
	RecordActionDownload = `download`
	// RecordActionApply 应用升级（重启生效：面板内重启 / 外部重启）
	RecordActionApply = `apply`
	// RecordActionRollback 手动回滚到备份版本
	RecordActionRollback = `rollback`
	// RecordActionWatchRollback 看门狗自动回滚（升级后未在窗口内恢复响应）
	RecordActionWatchRollback = `watch_rollback`
)

// 来源标识
const (
	RecordSourceManual   = `manual`   // 升级页手动操作
	RecordSourceAuto     = `auto`     // 闲时自动更新
	RecordSourceCLI      = `cli`      // 命令行 GoPanel -upgrade
	RecordSourceNode     = `node`     // 子节点升级（nodeagent）
	RecordSourceWatchdog = `watchdog` // 升级看门狗
)

const (
	// MaxRecordMsgLen 说明文案落库上限（超长截断，防止异常消息撑爆列宽）
	MaxRecordMsgLen = 255
	// RecordDefaultPageSize 升级记录列表默认每页条数
	RecordDefaultPageSize = 10
	// RecordMaxPageSize 升级记录列表每页条数上限
	RecordMaxPageSize = 100
)

// validRecordActions / validRecordSources 过滤参数的合法取值集合。
var (
	validRecordActions = map[string]bool{
		RecordActionDownload:      true,
		RecordActionApply:         true,
		RecordActionRollback:      true,
		RecordActionWatchRollback: true,
	}
	validRecordSources = map[string]bool{
		RecordSourceManual:   true,
		RecordSourceAuto:     true,
		RecordSourceCLI:      true,
		RecordSourceNode:     true,
		RecordSourceWatchdog: true,
	}
)

// ValidRecordAction 过滤参数的动作标识是否合法。
func ValidRecordAction(value string) bool { return validRecordActions[value] }

// ValidRecordSource 过滤参数的来源标识是否合法。
func ValidRecordSource(value string) bool { return validRecordSources[value] }

// UpgradeRecord 一条升级记录。
type UpgradeRecord struct {
	// ID 自增主键
	ID uint `gorm:"primaryKey;autoIncrement" json:"id"`
	// Created 发生时间（Unix 秒）
	Created int64 `json:"created"`
	// Channel 触发时的更新通道（stable / dev）
	Channel string `json:"channel" gorm:"size:16"`
	// Action 动作标识：download / apply / rollback / watch_rollback
	Action string `json:"action" gorm:"size:16"`
	// Source 触发来源：manual / auto / cli / node / watchdog
	Source string `json:"source" gorm:"size:16"`
	// FromVersion 触发时的运行版本（未知为空）
	FromVersion string `json:"from_version" gorm:"size:64"`
	// ToVersion 目标版本（下载 / 应用时为升级包版本；上传与回滚可能未知为空）
	ToVersion string `json:"to_version" gorm:"size:64"`
	// Success 是否成功（记录的都是终态动作，失败留痕供排查）
	Success bool `json:"success"`
	// Message 结果说明（超长截断）
	Message string `json:"message" gorm:"size:255"`
}

// TableName 表名。
func (UpgradeRecord) TableName() string { return `upgrade_record` }

// UpgradeRecordListParams 升级记录分页查询参数（过滤项为空串表示不过滤）。
type UpgradeRecordListParams struct {
	Page    int    `json:"page"`
	Size    int    `json:"size"`
	Channel string `json:"channel"`
	Action  string `json:"action"`
	Source  string `json:"source"`
}

// Normalize 规范化查询参数（默认分页、上限收敛、非法过滤项清空）。
func (p *UpgradeRecordListParams) Normalize() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.Size <= 0 {
		p.Size = RecordDefaultPageSize
	}
	if p.Size > RecordMaxPageSize {
		p.Size = RecordMaxPageSize
	}
	if !ValidRecordAction(p.Action) {
		p.Action = ``
	}
	if !ValidRecordSource(p.Source) {
		p.Source = ``
	}
}

// UpgradeRecordListResult 升级记录分页信封。
type UpgradeRecordListResult struct {
	List  []*UpgradeRecord `json:"list"`
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
}
