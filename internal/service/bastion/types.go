// Package bastion 堡垒机 SSH 主机管理。
//
// 与「SSH 管理」（sshmanager，管本机/宿主机 sshd 配置）不同，
// 本包管理的是「远端受管主机」：面板集中保存各服务器的连接地址与凭据，
// 由面板代用户发起 SSH 连接，用户端无需保存私钥，即「堡垒机」模式。
//
// 能力：
//   - 主机增删改查：名称、地址、端口、用户名、分组、备注；
//   - 凭据托管：密码 / 私钥 + 私钥口令，落库前 AES-GCM 加密，接口不回传明文；
//   - 连通性检测：使用托管凭据实际拨号 SSH，回写在线状态与失败原因；
//   - 安全码防护：开启后连接主机需先校验安全码，关闭亦需校验，防止会话被劫持后绕过。
//
// 文件划分（单文件不超过 250 行）：
//   - types.go    类型、错误与视图模型
//   - crypto.go   凭据加解密与安全码哈希
//   - client.go   SSH 拨号与连通性检测
//   - security.go 安全码配置读写与校验门禁
//   - service.go  业务逻辑入口
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// 业务错误哨兵（handler 依据 errors.Is 映射 HTTP 状态码）
var (
	// ErrNotFound 主机不存在
	ErrNotFound = errors.New(`目标主机不存在`)
	// ErrInvalidInput 入参不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrConflict 主机名称重复
	ErrConflict = errors.New(`主机名称已存在`)
	// ErrSecurityCodeRequired 需要先校验安全码
	ErrSecurityCodeRequired = errors.New(`需要校验安全码后才能操作`)
	// ErrSecurityCodeWrong 安全码错误
	ErrSecurityCodeWrong = errors.New(`安全码不正确`)
	// ErrSecurityCodeNotSet 尚未设置安全码
	ErrSecurityCodeNotSet = errors.New(`尚未设置安全码，请先设置`)
	// ErrCredentialMissing 缺少登录凭据
	ErrCredentialMissing = errors.New(`缺少登录凭据`)
	// ErrDialFailed SSH 连接失败
	ErrDialFailed = errors.New(`SSH 连接失败`)
)

// Credentials 已解密的登录凭据（仅内部使用，禁止返回给前端）
type Credentials struct {
	AuthType   string // password / key
	Username   string // SSH 登录用户名
	Password   string // 密码认证时的明文密码
	PrivateKey string // 私钥认证时的 PEM 内容
	Passphrase string // 私钥口令（可选）
	Host       string // 目标地址
	Port       int    // 目标端口
}

// HostInput 新增/编辑主机的入参
type HostInput struct {
	Name       string `json:"name" form:"name"`               // 主机显示名称（唯一）
	Host       string `json:"host" form:"host"`               // 主机地址（IP 或域名）
	Port       int    `json:"port" form:"port"`               // SSH 端口，取值 1-65535
	Username   string `json:"username" form:"username"`       // SSH 登录用户名
	AuthType   string `json:"auth_type" form:"auth_type"`     // 认证方式：password / key
	Password   string `json:"password" form:"password"`       // 仅新增或修改时传入；编辑留空表示沿用原值
	PrivateKey string `json:"private_key" form:"private_key"` // 同上
	Passphrase string `json:"passphrase" form:"passphrase"`   // 同上
	GroupUuid  string `json:"group_uuid" form:"group_uuid"`   // 所属分组UUID
	Remark     string `json:"remark" form:"remark"`           // 备注说明

	// LocalKeyName 本机私钥文件名（如 id_ed25519）。非空时从面板所在机器
	// 目标用户的 ~/.ssh 目录读取私钥，与 PrivateKey 二选一（后者优先）。
	LocalKeyName string `json:"local_key_name" form:"local_key_name"`
	// LocalKeyUser 读取本机私钥的目标用户（空=当前进程用户，再退 root）。
	LocalKeyUser string `json:"local_key_user" form:"local_key_user"`

	// RememberCredential 是否托管（记住）登录凭据：
	// 为 nil 时，新增按 true 处理、编辑沿用原设置；
	// 显式为 false 时不保存任何凭据，用户在连接时临时输入。
	RememberCredential *bool `json:"remember_credential" form:"remember_credential"`

	// AllowEmptyCredential 允许在没有密码/私钥时落库（主机清单导入场景）。
	// 补充凭据前该主机无法发起连接，列表会以「缺凭据」标识提示。
	AllowEmptyCredential bool `json:"-" form:"-"`
}

// rememberCredential 入参表达的凭据策略（nil 视为 true）
func (in *HostInput) rememberCredential() bool {
	return in.RememberCredential == nil || *in.RememberCredential
}

// Validate 校验入参（不含凭据存在性，凭据由 service 结合「是否编辑」判断）
func (in *HostInput) Validate() error {
	if strings.Compare(in.Name, ``) == 0 || strings.Compare(in.Host, ``) == 0 || strings.Compare(in.Username, ``) == 0 {
		return ErrInvalidInput
	}
	if in.Port <= 0 || in.Port > 65535 {
		return ErrInvalidInput
	}
	if !bastiondata.ValidAuthType(in.AuthType) {
		return ErrInvalidInput
	}
	return nil
}

// HostView 主机对外视图（剔除凭据，仅暴露「是否已配置」）
type HostView struct {
	Id                 uint   `json:"id"`                  // 主键 ID
	Uuid               string `json:"uuid"`                // 全局标识
	Name               string `json:"name"`                // 主机显示名称
	Host               string `json:"host"`                // 主机地址（IP 或域名）
	Port               int    `json:"port"`                // SSH 端口
	Username           string `json:"username"`            // 登录用户名
	AuthType           string `json:"auth_type"`           // 认证方式 password / key
	GroupUuid          string `json:"group_uuid"`          // 所属分组UUID
	Remark             string `json:"remark"`              // 备注
	Status             string `json:"status"`              // 连通状态：online / offline / 空（未检测）
	LastCheckAt        uint   `json:"last_check_at"`       // 最近一次连通性检测时间戳（秒）
	LastError          string `json:"last_error"`          // 最近一次检测失败原因
	Created            uint   `json:"created"`             // 创建时间戳（秒）
	Updated            uint   `json:"updated"`             // 更新时间戳（秒）
	RememberCredential bool   `json:"remember_credential"` // true=凭据已加密托管；false=连接时手动输入
	HasPassword        bool   `json:"has_password"`        // 是否已保存密码
	HasKey             bool   `json:"has_key"`             // 是否已保存私钥
	HasPassphrase      bool   `json:"has_passphrase"`      // 是否已保存私钥口令
}

// NewHostView 由数据模型构建对外视图
func NewHostView(m *bastiondata.Host) *HostView {
	if m == nil {
		return nil
	}
	return &HostView{
		Id:                 m.Id,
		Uuid:               m.Uuid,
		Name:               m.Name,
		Host:               m.Host,
		Port:               m.Port,
		Username:           m.Username,
		AuthType:           m.AuthType,
		GroupUuid:          m.GroupUuid,
		Remark:             m.Remark,
		Status:             m.Status,
		LastCheckAt:        m.LastCheckAt,
		LastError:          m.LastError,
		Created:            m.Created,
		Updated:            m.Updated,
		RememberCredential: m.IsRememberCredential(),
		HasPassword:        strings.Compare(m.Password, ``) != 0,
		HasKey:             strings.Compare(m.PrivateKey, ``) != 0,
		HasPassphrase:      strings.Compare(m.Passphrase, ``) != 0,
	}
}

// NewHostViews 批量转换视图
func NewHostViews(rows []*bastiondata.Host) []*HostView {
	out := make([]*HostView, 0, len(rows))
	for _, m := range rows {
		out = append(out, NewHostView(m))
	}
	return out
}

// CheckResult 连通性检测结果
type CheckResult struct {
	Status  string `json:"status"`  // online / offline
	Message string `json:"message"` // 成功为服务端标识，失败为原因
}

// SecurityView 安全码配置对外视图（不含摘要与盐）
type SecurityView struct {
	Enabled   bool  `json:"enabled"`    // 是否开启安全码防护
	UpdatedAt int64 `json:"updated_at"` // 安全码最近更新时间戳（秒）
}

// StatusView 堡垒机概览
type StatusView struct {
	Enabled        bool         `json:"enabled"`                   // 堡垒机功能是否启用（[bastion] enabled）
	ConfigFile     string       `json:"config_file,omitempty"`     // 配置文件路径（仅宿主机终端可改）
	DisabledReason string       `json:"disabled_reason,omitempty"` // 未启用时的开启指引
	Total          int          `json:"total"`                     // 主机总数
	Online         int          `json:"online"`                    // 在线数
	Offline        int          `json:"offline"`                   // 离线数
	Unknown        int          `json:"unknown"`                   // 未检测
	Security       SecurityView `json:"security"`                  // 安全码状态
}

// GateState 安全码门禁状态（供前端决定是否弹出安全码输入框）
type GateState struct {
	Required bool `json:"required"` // 本次操作是否需要安全码
	Enabled  bool `json:"enabled"`  // 安全码防护是否开启
	Verified bool `json:"verified"` // 当前会话是否已通过校验
	HasCode  bool `json:"has_code"` // 是否已设置安全码
}
