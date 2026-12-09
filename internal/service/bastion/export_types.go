// export_types.go 主机清单导出的入参与结果模型。
//
// 与「导入主机清单」互为反向能力：把面板中受管的主机导出成
// ssh_config（~/.ssh/config）或逐行清单（txt/csv），便于备份、
// 迁移到其他面板，或直接交给 ssh 命令使用。
//   - 支持格式：ssh_config 与 inventory，与导入的解析格式一一对应；
//   - 过滤条件：复用主机列表的查询条件（关键字 / 分组 / 状态）；
//   - 安全约束：默认不导出任何凭据；密码、私钥仅在「包含凭据」被显式
//     勾选时才由用户输入口令解密后写入文件，私钥口令同样需要单独勾选。
package bastion

import (
	"strings"
)

// ExportFormat 导出格式
type ExportFormat string

const (
	// ExportFormatSSHConfig OpenSSH 客户端配置（Host 块）
	ExportFormatSSHConfig ExportFormat = `ssh_config`
	// ExportFormatInventory 通用主机清单（每行一台：地址[:端口] [用户] [名称] [分组]）
	ExportFormatInventory ExportFormat = `inventory`
)

// ValidExportFormat 校验导出格式取值
func ValidExportFormat(v ExportFormat) bool {
	switch v {
	case ExportFormatSSHConfig, ExportFormatInventory:
		return true
	}
	return false
}

// ExportOptions 导出选项（由前端导出弹窗提交）
type ExportOptions struct {
	Format ExportFormat `json:"format" form:"format"` // 导出格式，默认 ssh_config

	Keyword   string `json:"keyword" form:"keyword"`       // 名称/地址/用户 关键字（与列表筛选一致）
	GroupUuid string `json:"group_uuid" form:"group_uuid"` // 分组UUID
	Status    string `json:"status" form:"status"`         // 状态 online/offline/unknown

	IncludePassword   bool `json:"include_password" form:"include_password"`       // 导出密码（明文）
	IncludePrivateKey bool `json:"include_private_key" form:"include_private_key"` // 导出私钥（明文）
	IncludePassphrase bool `json:"include_passphrase" form:"include_passphrase"`   // 导出私钥口令（明文）

	SecurityCode string `json:"security_code" form:"security_code"` // 安全码（开启防护且导出凭据时必填）
}

// Normalize 规范化导出选项
func (o *ExportOptions) Normalize() {
	if strings.Compare(string(o.Format), ``) == 0 {
		o.Format = ExportFormatSSHConfig
	}
	o.Keyword = strings.TrimSpace(o.Keyword)
	o.GroupUuid = strings.TrimSpace(o.GroupUuid)
	o.Status = strings.ToLower(strings.TrimSpace(o.Status))
	o.SecurityCode = strings.TrimSpace(o.SecurityCode)
}

// CredentialFree 是否不导出任何凭据
func (o *ExportOptions) CredentialFree() bool {
	return !o.IncludePassword && !o.IncludePrivateKey && !o.IncludePassphrase
}

// ExportFile 导出结果（文件名 + 内容）
type ExportFile struct {
	Name    string       `json:"name"`    // 建议文件名
	Format  ExportFormat `json:"format"`  // 实际导出格式
	Total   int          `json:"total"`   // 导出的主机数量
	Content string       `json:"content"` // 文件内容
	// Warnings 导出告警（如未导出凭据、主机缺少必要凭据等）
	Warnings []string `json:"warnings"`
}
