// import_types.go 主机清单导入的入参与结果模型。
//
// 设计目标：把本地已有的 SSH 配置（~/.ssh/config）或自建主机清单
// 一次性导入堡垒机，免去逐台手工录入。
//   - 支持格式：OpenSSH 客户端配置（ssh_config）与通用主机清单（txt/csv）；
//   - 凭据可选：清单中通常只有地址与用户名，密码/私钥可由导入时统一指定；
//   - 安全约束：解析结果中的凭据不落日志、不回传前端，仅以「是否已配置」标识。
package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// ImportFormat 导入格式
type ImportFormat string

const (
	// ImportFormatAuto 自动识别（按内容判断 ssh_config / inventory）
	ImportFormatAuto ImportFormat = `auto`
	// ImportFormatSSHConfig OpenSSH 客户端配置（Host 块）
	ImportFormatSSHConfig ImportFormat = `ssh_config`
	// ImportFormatInventory 通用主机清单（每行一台：地址[:端口] [用户] [名称] [分组]）
	ImportFormatInventory ImportFormat = `inventory`
)

// ValidImportFormat 校验导入格式取值
func ValidImportFormat(v ImportFormat) bool {
	switch v {
	case ImportFormatAuto, ImportFormatSSHConfig, ImportFormatInventory:
		return true
	}
	return false
}

// ImportGroupMode 分组归属策略
type ImportGroupMode string

const (
	// ImportGroupKeep 使用清单中解析到的分组；清单未指定时留空
	ImportGroupKeep ImportGroupMode = `keep`
	// ImportGroupOverwrite 统一归入「导入分组」（未填写时不改动清单分组）
	ImportGroupOverwrite ImportGroupMode = `overwrite`
	// ImportGroupIgnore 忽略清单分组，一律不设置分组
	ImportGroupIgnore ImportGroupMode = `ignore`
)

// ValidImportGroupMode 校验分组策略取值
func ValidImportGroupMode(v ImportGroupMode) bool {
	switch v {
	case ImportGroupKeep, ImportGroupOverwrite, ImportGroupIgnore:
		return true
	}
	return false
}

// ImportOptions 导入选项（由前端导入弹窗提交）
type ImportOptions struct {
	Format    ImportFormat    `json:"format" form:"format"`         // 解析格式，默认 auto
	GroupMode ImportGroupMode `json:"group_mode" form:"group_mode"` // 分组策略，默认 keep
	GroupUuid string          `json:"group_uuid" form:"group_uuid"` // 归入分组UUID（策略为 overwrite 时生效）

	Username   string `json:"username" form:"username"`       // 统一登录用户（覆盖清单中的用户）
	AuthType   string `json:"auth_type" form:"auth_type"`     // 统一认证方式（password / key / 空=清单默认）
	Password   string `json:"password" form:"password"`       // 统一密码（与私钥二选一）
	PrivateKey string `json:"private_key" form:"private_key"` // 统一私钥内容
	Passphrase string `json:"passphrase" form:"passphrase"`   // 统一私钥口令

	Remark string `json:"remark" form:"remark"` // 统一备注（覆盖清单备注）

	OverwriteFlag bool `json:"overwrite" form:"overwrite"` // 同名主机是否覆盖更新（默认跳过）
}

// Validate 校验导入选项（在 Normalize 之前调用，避免非法值被默认值覆盖）
func (o *ImportOptions) Validate() error {
	if strings.Compare(string(o.Format), ``) != 0 && !ValidImportFormat(o.Format) {
		return ErrInvalidInput
	}
	if strings.Compare(string(o.GroupMode), ``) != 0 && !ValidImportGroupMode(o.GroupMode) {
		return ErrInvalidInput
	}
	if strings.Compare(o.AuthType, ``) != 0 && !bastiondata.ValidAuthType(o.AuthType) {
		return ErrInvalidInput
	}
	return nil
}

// Normalize 规范化导入选项
func (o *ImportOptions) Normalize() {
	if strings.Compare(string(o.Format), ``) == 0 {
		o.Format = ImportFormatAuto
	}
	if strings.Compare(string(o.GroupMode), ``) == 0 {
		o.GroupMode = ImportGroupKeep
	}
	o.GroupUuid = strings.TrimSpace(o.GroupUuid)
	o.Username = strings.TrimSpace(o.Username)
	o.AuthType = strings.ToLower(strings.TrimSpace(o.AuthType))
	o.Remark = strings.TrimSpace(o.Remark)
}

// ImportedHost 从清单中解析出的一台主机（凭据来自选项，不来自清单）
type ImportedHost struct {
	Name       string `json:"name"`        // 主机显示名称
	Host       string `json:"host"`        // 主机地址（IP / 域名）
	Port       int    `json:"port"`        // SSH 端口
	Username   string `json:"username"`    // SSH 登录用户名
	AuthType   string `json:"auth_type"`   // 认证方式 password / key
	Group      string `json:"group"`       // 所属分组
	Remark     string `json:"remark"`      // 备注
	Passphrase string `json:"-"`           // 统一私钥口令（落库加密，不回传）
	HostNameOk bool   `json:"-"`           // ssh_config 中是否显式声明过 HostName
	Line       int    `json:"line"`        // 来源行号（便于定位清单问题）
	HasCred    bool   `json:"has_cred"`    // 是否已从统一凭据中获得密码/私钥
	SkipReason string `json:"skip_reason"` // 非空表示将在导入阶段跳过（附原因）
}

// ImportParseError 清单解析失败（附行号，便于定位）
type ImportParseError struct {
	Line int    // 出错所在行号
	Msg  string // 错误描述
}

// Error 实现 error 接口
func (e *ImportParseError) Error() string {
	return e.Msg
}

// ImportResult 导入结果（返回给前端）
type ImportResult struct {
	Format    ImportFormat        `json:"format"`     // 实际使用的格式
	Total     int                 `json:"total"`      // 清单中解析出的主机总数
	Created   int                 `json:"created"`    // 成功新增数量
	Updated   int                 `json:"updated"`    // 覆盖更新数量（策略为覆盖时）
	Skipped   int                 `json:"skipped"`    // 跳过数量（重复 / 无效）
	Failed    int                 `json:"failed"`     // 失败数量
	Group     string              `json:"group"`      // 实际归入的分组（名，兼容展示）
	GroupUuid string              `json:"group_uuid"` // 实际归入的分组UUID
	Items     []*ImportResultItem `json:"items"`      // 逐条处理结果
	Warnings  []string            `json:"warnings"`   // 整体告警（如统一凭据缺失）
}

// ImportResultItem 单台主机的导入结果
type ImportResultItem struct {
	Name    string `json:"name"`    // 主机名称
	Host    string `json:"host"`    // 主机地址
	Port    int    `json:"port"`    // SSH 端口
	Line    int    `json:"line"`    // 来源清单行号
	Action  string `json:"action"`  // created / updated / skipped / failed
	Message string `json:"message"` // 处理说明（跳过或失败原因）
}
