// responses.go 备份中心的响应视图（凭据脱敏、记录扩展展示、统计）。
package backup

import "strings"

// AccountView 账号视图（凭据脱敏输出）
type AccountView struct {
	Id              uint   `json:"id"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	RootPath        string `json:"root_path"`
	AccessKeyMasked string `json:"access_key_masked"` // AccessKey 尾 4 位（仅辨识用）
	HasCredential   bool   `json:"has_credential"`    // 是否已配置凭据
	PathStyle       bool   `json:"path_style"`
	Enabled         bool   `json:"enabled"`
	Status          string `json:"status"`
	StatusMsg       string `json:"status_msg"`
	Remark          string `json:"remark"`
	Created         uint   `json:"created"`
}

// MaskKey 掩码展示密钥：保留尾 4 位，其余以 * 代替。
func MaskKey(v string) string {
	if strings.Compare(v, ``) == 0 {
		return ``
	}
	if len(v) <= 4 {
		return `****`
	}
	return `****` + v[len(v)-4:]
}

// RecordView 备份记录视图（追加账号名等展示字段）
type RecordView struct {
	BackupRecord
	AccountName string `json:"account_name"` // 存储账号名（已停用 / 删除的账号回退为空）
	PlanName    string `json:"plan_name"`    // 触发计划名（手工为空）
}

// PlanView 计划视图（追加目标数等派生字段）
type PlanView struct {
	BackupPlan
	TargetCount int `json:"target_count"` // 目标数（0 = 全部）
	AccountCnt  int `json:"account_cnt"`  // 上传账号数
}

// TargetView 可备份目标视图（备份 / 计划表单的目标下拉数据源）
type TargetView struct {
	Id     uint   `json:"id"`     // 目标 ID（目录类为 0）
	Name   string `json:"name"`   // 名称（应用标识 / 实例名 / 目录路径）
	Detail string `json:"detail"` // 补充说明（版本 / 类型 / 状态）
}

// StatsView 备份概览统计
type StatsView struct {
	Total        int64 `json:"total"`          // 备份记录总数
	Success      int64 `json:"success"`        // 成功数
	Failed       int64 `json:"failed"`         // 失败数
	TotalSize    int64 `json:"total_size"`     // 备份包总大小（字节）
	LastBackupAt uint  `json:"last_backup_at"` // 最近一次备份时间（Unix 秒，0 = 无）
}

// TestResult 连通性测试结果
type TestResult struct {
	Ok      bool   `json:"ok"`      // 是否通过
	Message string `json:"message"` // 结果说明（失败时含原因）
}
