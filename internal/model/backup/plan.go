// plan.go 定时备份计划实体。
//
// 计划描述「何时对哪些目标做备份、传到哪些账号、保留几份」。
// Spec 为 5 段 cron 表达式；调度器按 Enabled 重建条目，NextRunAt 仅供展示。
package backup

import (
	"strconv"
	"strings"
)

// BackupPlan 定时备份计划。
type BackupPlan struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id"`                      // 主键ID
	Name        string `gorm:"column:name;size:120" json:"name"`                    // 名称
	TargetType  string `gorm:"column:target_type;size:20;index" json:"target_type"` // 目标类型：app / database / directory
	TargetIds   string `gorm:"column:target_ids;size:500" json:"target_ids"`        // 目标 ID 集合（逗号分隔；空或 all = 全部）
	Spec        string `gorm:"column:spec;size:64" json:"spec"`                     // cron 表达式（5 段）
	AccountIds  string `gorm:"column:account_ids;size:200" json:"account_ids"`      // 上传账号 ID 集合（逗号分隔）
	Retention   int    `gorm:"column:retention;default:7" json:"retention"`         // 保留份数（按计划 + 目标计）
	Retry       int    `gorm:"column:retry;default:1" json:"retry"`                 // 失败重试次数
	Enabled     bool   `gorm:"column:enabled;default:true" json:"enabled"`          // 启用
	Running     bool   `gorm:"column:running" json:"running"`                       // 执行中（防重叠标记）
	LastRunAt   uint   `gorm:"column:last_run_at" json:"last_run_at"`               // 最近执行时间（Unix 秒）
	LastStatus  string `gorm:"column:last_status;size:20" json:"last_status"`       // 最近执行状态：success / failed
	LastMessage string `gorm:"column:last_message;size:500" json:"last_message"`    // 最近执行结果说明
	NextRunAt   uint   `gorm:"column:next_run_at" json:"next_run_at"`               // 下次执行时间（Unix 秒，展示用）
	Remark      string `gorm:"column:remark;size:255" json:"remark"`                // 备注
	Created     uint   `gorm:"column:created" json:"created"`                       // 创建时间（Unix 秒）
	Updated     uint   `gorm:"column:updated" json:"updated"`                       // 修改时间（Unix 秒）
}

// TableName 表名
func (BackupPlan) TableName() string { return `backup_plan` }

// TargetAll 目标集合的「全部」占位值
const TargetAll = `all`

// TargetIdList 解析目标 ID 集合；空或 all 返回 nil（表示全部目标）
func (m *BackupPlan) TargetIdList() []uint {
	return parseIdList(m.TargetIds)
}

// AccountIdList 解析上传账号 ID 集合
func (m *BackupPlan) AccountIdList() []uint {
	return parseIdList(m.AccountIds)
}

// ParseIdList 解析逗号分隔的数字 ID 列表（导出：记录侧清理用）；空或 all 返回 nil
func ParseIdList(raw string) []uint { return parseIdList(raw) }

// parseIdList 解析逗号分隔的数字 ID 列表；空或含 all 返回 nil
func parseIdList(raw string) []uint {
	fields := strings.Split(strings.TrimSpace(raw), `,`)
	ids := make([]uint, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if strings.Compare(f, ``) == 0 || strings.EqualFold(f, TargetAll) {
			return nil
		}
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil || v == 0 {
			continue
		}
		ids = append(ids, uint(v))
	}
	return ids
}

// JoinIds 把 ID 集合序列化为逗号分隔串（供写入 TargetIds / AccountIds）
func JoinIds(ids []uint) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatUint(uint64(id), 10))
	}
	return strings.Join(parts, `,`)
}
