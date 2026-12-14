// Responses.go SSH 管理域的读操作响应体（出参）。
package ssh

// StatusResult SSH 概览响应（GET /ssh/status）。
type StatusResult struct {
	Status      *Status      `json:"status"`      // 状态
	Environment *Environment `json:"environment"` // 环境
}

// KeyListResult 公钥列表响应（GET /ssh/keys）。
type KeyListResult struct {
	List        []*AuthorizedKey `json:"list"`        // 列表
	Total       int              `json:"total"`       // 总计
	User        string           `json:"user"`        // 用户名
	Path        string           `json:"path"`        // 路径
	Environment *Environment     `json:"environment"` // 环境
}

// KeyResult 单公钥响应（POST /ssh/keys、POST /ssh/keys/generate）。
type KeyResult struct {
	Key *AuthorizedKey `json:"key"` // 公钥记录
}

// GeneratedKeyResult 生成密钥对响应（POST /ssh/keys/generate）。
type GeneratedKeyResult struct {
	Key *GeneratedKey `json:"key"` // 公钥记录
}

// PrivateKeyListResult 私钥列表响应（GET /ssh/private-keys）。
type PrivateKeyListResult struct {
	List        []*PrivateKey `json:"list"`        // 私钥列表（按名称排序）
	Total       int           `json:"total"`       // 数量
	User        string        `json:"user"`        // 目标用户
	Home        string        `json:"home"`        // 用户家目录
	Environment *Environment  `json:"environment"` // 执行环境
}

// PrivateKeyCreateResult 创建私钥响应（POST /ssh/private-keys）。
type PrivateKeyCreateResult struct {
	Key  *GeneratedKey `json:"key"`  // 生成的密钥对（私钥内容仅在本次完整返回）
	Item *PrivateKey   `json:"item"` // 落盘后的私钥档案
}

// PrivateKeyDetailResult 私钥详情响应（GET /ssh/private-keys/:name）。
type PrivateKeyDetailResult struct {
	Item            *PrivateKey `json:"item"`             // 私钥档案
	PrivateKey      string      `json:"private_key"`      // PEM 私钥内容
	PublicKey       string      `json:"public_key"`       // 同名 .pub 内容（不存在时为空）
	Passphrase      string      `json:"passphrase"`       // 托管的私钥口令（未托管时为空）
	PassphraseSaved bool        `json:"passphrase_saved"` // 口令是否已在面板托管（可复制）
}

// RootLoginResult 设置 root 登录权限响应（POST /ssh/root-login）。
type RootLoginResult struct {
	Backup string    `json:"backup"`  // 写入前的配置文件备份路径
	Value  RootLogin `json:"value"`   // 生效档位
	Label  string    `json:"label"`   // 档位中文说明
	NeedRS bool      `json:"need_rs"` // 是否需要重载 SSH 服务
}

// LoginModeResult 设置全局登录方式响应（POST /ssh/login-mode）。
type LoginModeResult struct {
	Backup       string    `json:"backup"`        // 写入前的配置文件备份路径
	Value        LoginMode `json:"value"`         // 生效的全局登录方式
	Label        string    `json:"label"`         // 登录方式说明
	NeedRS       bool      `json:"need_rs"`       // 是否需要重载 SSH 服务
	RootAdjusted bool      `json:"root_adjusted"` // 是否因切换到仅密钥而同步调整了 root 档位
	RootValue    RootLogin `json:"root_value"`    // 调整后的 root 档位
	RootLabel    string    `json:"root_label"`    // 调整后的 root 档位说明
}

// WhitelistResult 设置登录白名单响应（POST /ssh/whitelist）。
type WhitelistResult struct {
	Backup string        `json:"backup"` // 修改前的备份文件路径
	Mode   WhitelistMode `json:"mode"`   // 生效模式
}

// LoginLogResult 登录日志查询结果。
type LoginLogResult struct {
	List  []*LoginRecord `json:"list"`  // 列表
	Total int            `json:"total"` // 总计
	Page  int            `json:"page"`  // 页
	Size  int            `json:"size"`  // 大小
	Files []string       `json:"files"` // 实际读取的日志文件
}

// TerminalAccessInfo 宿主机终端访问管控信息（GET /ssh/terminal_access，终端页说明展示）。
type TerminalAccessInfo struct {
	ClientIP   string   `json:"client_ip"`             // 当前客户端 IP
	Allowed    bool     `json:"allowed"`               // 当前来源是否可访问终端（白名单或安全码任一命中）
	IPAllowed  bool     `json:"ip_allowed"`            // 当前 IP 是否在白名单内
	Reason     string   `json:"reason,omitempty"`      // 不可访问时的提示
	ConfigFile string   `json:"config_file"`           // 生效配置文件路径（白名单所在文件）
	AllowIPs   []string `json:"allow_ips"`             // 当前生效白名单条目（shell 修改后数秒内自动生效）
	IgnoredIPs []string `json:"ignored_ips,omitempty"` // 已忽略条目（0.0.0.0 / :: 等任意来源写法）
	Configured bool     `json:"configured"`            // 是否已配置有效白名单（false = 白名单不放行任何来源）
	// SecurityAvailable 该功能是否支持安全码通道（宿主机终端支持；远程桌面仅白名单）
	SecurityAvailable bool `json:"security_available"`
	// SecurityCodeSet 是否已设置安全码（未设置时只能走 IP 白名单）
	SecurityCodeSet bool `json:"security_code_set"`
	// SecurityVerified 本次会话是否已通过安全码校验（30 分钟内免重复输入）
	SecurityVerified bool `json:"security_verified"`
}

// TerminalSecurityStatus 宿主机终端安全码状态（GET /ssh/terminal_security）。
type TerminalSecurityStatus struct {
	// HasCode 是否已设置安全码（false = 只能用 IP 白名单准入）
	HasCode bool `json:"has_code"`
	// Verified 本次会话是否已通过安全码校验
	Verified bool `json:"verified"`
	// Required 本次请求若要打开终端是否必须输入安全码
	// （已设置安全码 + IP 不在白名单 + 本次会话未通过校验）
	Required bool `json:"required"`
	// UpdatedAt 安全码最近更新时间（Unix 秒，未设置时为 0）
	UpdatedAt int64 `json:"updated_at"`
}

// GuardianLogsResponse SSH 守护日志响应。
type GuardianLogsResponse struct {
	Logs string `json:"logs"` // 守护模块最近日志
}
