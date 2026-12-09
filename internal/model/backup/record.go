// record.go 备份记录实体与取值常量。
//
// 备份记录是统一备份中心的账本：应用 / 数据库 / 目录三类目标的每次备份
// 与恢复都落一条记录，保留策略（份数清理）也按记录执行。
package backup

import "strings"

// 备份目标类型
const (
	// TargetApp 应用（store 已安装应用）
	TargetApp = `app`
	// TargetDatabase 数据库实例
	TargetDatabase = `database`
	// TargetDirectory 宿主机目录
	TargetDirectory = `directory`
)

// 触发方式
const (
	// TriggerManual 手工触发
	TriggerManual = `manual`
	// TriggerPlan 计划触发
	TriggerPlan = `plan`
)

// 记录动作
const (
	// ActionBackup 备份
	ActionBackup = `backup`
	// ActionRestore 恢复
	ActionRestore = `restore`
)

// 记录状态
const (
	// StatusWaiting 等待执行
	StatusWaiting = `waiting`
	// StatusRunning 执行中
	StatusRunning = `running`
	// StatusSuccess 成功
	StatusSuccess = `success`
	// StatusFailed 失败
	StatusFailed = `failed`
)

// ValidTarget 校验目标类型取值
func ValidTarget(v string) bool {
	switch v {
	case TargetApp, TargetDatabase, TargetDirectory:
		return true
	}
	return false
}

// ValidRecordStatus 校验记录状态取值
func ValidRecordStatus(v string) bool {
	switch v {
	case StatusWaiting, StatusRunning, StatusSuccess, StatusFailed:
		return true
	}
	return false
}

// ValidTrigger 校验触发方式取值
func ValidTrigger(v string) bool {
	return strings.EqualFold(v, TriggerManual) || strings.EqualFold(v, TriggerPlan)
}

// BackupRecord 备份记录。
type BackupRecord struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id"`                       // 主键ID
	PlanId     uint   `gorm:"column:plan_id;index" json:"plan_id"`                  // 触发计划 ID（0 = 手工）
	AccountId  uint   `gorm:"column:account_id;index" json:"account_id"`            // 主存储账号 ID（下载用）
	AccountIds string `gorm:"column:account_ids;size:200" json:"account_ids"`       // 全部上传账号 ID（逗号分隔，保留清理时逐账号删远端）
	Trigger    string `gorm:"column:trigger;size:10" json:"trigger"`                // 触发方式：manual / plan
	TargetType string `gorm:"column:target_type;size:20;index" json:"target_type"`  // 目标类型：app / database / directory
	TargetId   uint   `gorm:"column:target_id" json:"target_id"`                    // 目标 ID（应用安装 ID / 实例 ID；目录为 0）
	TargetName string `gorm:"column:target_name;size:200;index" json:"target_name"` // 目标名（应用标识 / 实例名 / 目录路径）
	DetailName string `gorm:"column:detail_name;size:300" json:"detail_name"`       // 附加信息（库名 / 目录排除规则；恢复语义见各执行体）
	FileName   string `gorm:"column:file_name;size:300" json:"file_name"`           // 备份包文件名
	Size       int64  `gorm:"column:size" json:"size"`                              // 备份包大小（字节，完成时落库）
	Status     string `gorm:"column:status;size:20;index" json:"status"`            // 状态：waiting / running / success / failed
	Message    string `gorm:"column:message;size:500" json:"message"`               // 结果说明 / 失败原因
	TaskId     string `gorm:"column:task_id;size:40" json:"task_id"`                // 关联任务中心任务 ID
	Manifest   string `gorm:"column:manifest;type:text" json:"-" xml:"-"`           // 包内元数据清单 JSON（恢复校验用）
	Created    uint   `gorm:"column:created" json:"created"`                        // 创建时间（Unix 秒）
}

// TableName 表名
func (BackupRecord) TableName() string { return `backup_record` }
