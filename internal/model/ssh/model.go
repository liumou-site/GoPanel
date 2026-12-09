// model.go SSH 管理域的领域结构体、领域枚举与领域方法。
//
// 覆盖：服务状态与环境、root 登录档位、authorized_keys 公钥、
// 登录日志解析结果、登录白名单。
package ssh

import "strings"

// Environment 当前执行环境（供前端展示与引导）。
type Environment struct {
	ConfigPath  string `json:"config_path"`  // 实际使用的 sshd_config 路径
	ServiceName string `json:"service_name"` // SSH 服务名（sshd / ssh）
	Available   bool   `json:"available"`    // 是否检测到 sshd 配置
	CanRestart  bool   `json:"can_restart"`  // 是否可执行服务重载/重启
	CanManage   bool   `json:"can_manage"`   // 是否可写入 SSH 配置与 authorized_keys
	Hint        string `json:"hint"`         // 部署/权限提示
}

// Status SSH 服务状态。
type Status struct {
	Installed   bool   `json:"installed"`    // 是否安装 sshd
	Running     bool   `json:"running"`      // 服务是否运行中
	Enabled     bool   `json:"enabled"`      // 是否开机自启
	Version     string `json:"version"`      // sshd 版本
	Port        string `json:"port"`         // 监听端口（取自配置文件）
	ServiceName string `json:"service_name"` // 服务名
}

// RootLogin root 登录权限档位。
type RootLogin string

const (
	// RootLoginNo 禁止 root 登录（推荐）
	RootLoginNo RootLogin = `no`
	// RootLoginProhibitPassword 禁止密码登录，仅允许密钥
	RootLoginProhibitPassword RootLogin = `prohibit-password`
	// RootLoginYes 允许 root 密码登录（不推荐）
	RootLoginYes RootLogin = `yes`
)

// Valid 校验档位取值
func (r RootLogin) Valid() bool {
	switch r {
	case RootLoginNo, RootLoginProhibitPassword, RootLoginYes:
		return true
	}
	return false
}

// Label 档位中文说明
func (r RootLogin) Label() string {
	switch r {
	case RootLoginNo:
		return `禁止 root 登录`
	case RootLoginProhibitPassword:
		return `仅允许密钥登录 root`
	case RootLoginYes:
		return `允许 root 密码登录`
	}
	return string(r)
}

// RootLoginInfo root 登录权限信息（GET /ssh/root-login 响应）。
type RootLoginInfo struct {
	Value          RootLogin         `json:"value"`           // 当前档位
	Label          string            `json:"label"`           // 档位说明
	Explicit       bool              `json:"explicit"`        // 是否为配置中显式设置（false=使用默认值）
	Default        RootLogin         `json:"default"`         // 默认值
	Password       bool              `json:"password"`        // 是否允许密码认证（PasswordAuthentication）
	Config         string            `json:"config"`          // 配置文件路径
	Options        []RootLoginOption `json:"options"`         // 可选档位（受全局登录方式限制）
	PublicKey      bool              `json:"public_key"`      // 是否允许公钥认证
	GlobalMode     LoginMode         `json:"global_mode"`     // 当前全局登录方式
	GlobalLabel    string            `json:"global_label"`    // 全局登录方式说明
	GlobalExplicit bool              `json:"global_explicit"` // 全局方式是否显式配置
	Inconsistent   bool              `json:"inconsistent"`    // root 档位是否与全局方式冲突
}

// RootLoginOption root 登录档位下拉选项。
type RootLoginOption struct {
	Value    string `json:"value"`              // 档位
	Label    string `json:"label"`              // 展示名
	Disabled bool   `json:"disabled,omitempty"` // 是否因全局登录方式限制而不可选
	Reason   string `json:"reason,omitempty"`   // 不可选原因
}

// LoginMode 全局 SSH 登录方式（决定是否允许密码认证）。
type LoginMode string

const (
	// LoginModePassword 允许密码登录（公钥与密码均可）
	LoginModePassword LoginMode = `password`
	// LoginModeKeyOnly 仅允许密钥登录（全局禁用密码认证）
	LoginModeKeyOnly LoginMode = `key-only`
)

// Valid 校验全局登录方式取值
func (m LoginMode) Valid() bool {
	switch m {
	case LoginModePassword, LoginModeKeyOnly:
		return true
	}
	return false
}

// Label 全局登录方式中文说明
func (m LoginMode) Label() string {
	switch m {
	case LoginModePassword:
		return `允许密码登录`
	case LoginModeKeyOnly:
		return `仅密钥登录`
	}
	return string(m)
}

// PasswordEnabled 是否允许密码认证
func (m LoginMode) PasswordEnabled() bool {
	return !strings.EqualFold(string(m), string(LoginModeKeyOnly))
}

// AllowsRoot 判断 root 登录档位是否落在全局登录方式允许的子集内。
// 仅密钥模式下 root 只能「禁止登录」或「仅密钥登录」；允许密码模式下三档均可。
func (m LoginMode) AllowsRoot(r RootLogin) bool {
	if !r.Valid() {
		return false
	}
	if strings.EqualFold(string(m), string(LoginModeKeyOnly)) {
		return strings.EqualFold(string(r), string(RootLoginNo)) || strings.EqualFold(string(r), string(RootLoginProhibitPassword))
	}
	return true
}

// LoginModeOption 全局登录方式下拉选项。
type LoginModeOption struct {
	Value       string `json:"value"`       // 档位 password / key-only
	Label       string `json:"label"`       // 展示名
	Description string `json:"description"` // 说明
}

// GlobalLoginInfo 全局登录方式信息（GET /ssh/login-mode 响应）。
type GlobalLoginInfo struct {
	Mode         LoginMode         `json:"mode"`         // 当前全局登录方式
	Label        string            `json:"label"`        // 当前方式说明
	Explicit     bool              `json:"explicit"`     // 是否为配置中显式设置（false=使用默认值）
	Password     bool              `json:"password"`     // 是否允许密码认证（PasswordAuthentication）
	PublicKey    bool              `json:"public_key"`   // 是否允许公钥认证（PubkeyAuthentication）
	Config       string            `json:"config"`       // 配置文件路径
	Options      []LoginModeOption `json:"options"`      // 可选全局登录方式
	Root         RootLogin         `json:"root"`         // 当前 root 登录档位
	RootLabel    string            `json:"root_label"`   // 当前 root 登录档位说明
	Inconsistent bool              `json:"inconsistent"` // root 档位是否与全局方式冲突（仅存量配置可能为 true）
}

// KeyType 密钥算法类型。
type KeyType string

const (
	// KeyTypeEd25519 ed25519（推荐）
	KeyTypeEd25519 KeyType = `ed25519`
	// KeyTypeRSA rsa
	KeyTypeRSA KeyType = `rsa`
	// KeyTypeECDSA ecdsa
	KeyTypeECDSA KeyType = `ecdsa`
)

// Valid 校验算法取值
func (k KeyType) Valid() bool {
	switch k {
	case KeyTypeEd25519, KeyTypeRSA, KeyTypeECDSA:
		return true
	}
	return false
}

// AuthorizedKey authorized_keys 中的一条公钥记录。
type AuthorizedKey struct {
	ID          string `json:"id"`          // 记录标识（用于定位与前端 key）
	Line        int    `json:"line"`        // 行号（从 1 开始）
	Type        string `json:"type"`        // 算法类型 ssh-ed25519 / ssh-rsa ...
	Key         string `json:"key"`         // Base64 密钥体（展示用，可按需截断）
	Fingerprint string `json:"fingerprint"` // SHA256 指纹
	Comment     string `json:"comment"`     // 备注（公钥尾部注释）
	Options     string `json:"options"`     // 公钥前缀选项（command=、no-pty 等）
	Disabled    bool   `json:"disabled"`    // 是否被注释禁用
	Raw         string `json:"-"`           // 原始行内容（内部定位用）
}

// GeneratedKey 生成的密钥对。
type GeneratedKey struct {
	Type        KeyType `json:"type"`        // 密钥类型
	Bits        int     `json:"bits"`        // 位数
	PrivateKey  string  `json:"private_key"` // 私钥内容
	PublicKey   string  `json:"public_key"`  // 公钥
	Fingerprint string  `json:"fingerprint"` // SHA-256 指纹
	Comment     string  `json:"comment"`     // 备注
}

// PrivateKey 用户 ~/.ssh 下的一份私钥档案。
type PrivateKey struct {
	Name        string `json:"name"`        // 文件名（不含目录）
	Type        string `json:"type"`        // 算法类型 ssh-ed25519 / ssh-rsa ...（无法解析时为 PEM 块类型）
	Fingerprint string `json:"fingerprint"` // SHA256 指纹（加密私钥且无同名 .pub 时为空）
	Comment     string `json:"comment"`     // 描述（取自同名公钥的备注字段，创建时填写）
	Encrypted   bool   `json:"encrypted"`   // 私钥是否设置口令
	HasPub      bool   `json:"has_pub"`     // 是否存在同名 .pub 公钥文件
	Size        int64  `json:"size"`        // 文件大小（字节）
	Updated     int64  `json:"updated"`     // 最近修改时间（Unix 秒）
	Path        string `json:"path"`        // 目标环境中的绝对路径（~/.ssh/<name>）
}

// LoginRecord SSH 登录日志记录（统一模型）。
type LoginRecord struct {
	Time      int64  `json:"time"`       // Unix 时间戳（秒）
	TimeText  string `json:"time_text"`  // 格式化时间
	User      string `json:"user"`       // 登录用户
	IP        string `json:"ip"`         // 来源 IP
	Port      string `json:"port"`       // 来源端口
	Method    string `json:"method"`     // 认证方式（password / publickey / ...）
	Success   bool   `json:"success"`    // 是否成功
	PID       string `json:"pid"`        // sshd 进程号
	Raw       string `json:"raw"`        // 原始日志行（便于排查）
	Source    string `json:"source"`     // 来源文件（secure / auth.log / wtmp）
	Hostname  string `json:"hostname"`   // 客户端主机名（wtmp 可用）
	SessionID string `json:"session_id"` // 会话标识（wtmp 可用）
	TTY       string `json:"tty"`        // 终端（wtmp 可用）
}

// WhitelistMode 白名单模式。
type WhitelistMode string

const (
	// WhitelistModeAllow AllowUsers：仅名单内用户可登录
	WhitelistModeAllow WhitelistMode = `allow`
	// WhitelistModeDeny DenyUsers：名单内用户禁止登录
	WhitelistModeDeny WhitelistMode = `deny`
	// WhitelistModeOff 关闭（清理 AllowUsers / DenyUsers）
	WhitelistModeOff WhitelistMode = `off`
)

// Valid 校验模式取值
func (m WhitelistMode) Valid() bool {
	switch m {
	case WhitelistModeAllow, WhitelistModeDeny, WhitelistModeOff:
		return true
	}
	return false
}

// WhitelistEntry 登录白名单条目。
type WhitelistEntry struct {
	User string `json:"user"` // 系统账号
	From string `json:"from"` // 限定来源（AllowUsers user@host 形式，可选）
	Raw  string `json:"raw"`  // 原始规则文本
}

// Whitelist 登录白名单配置（GET /ssh/whitelist 响应）。
type Whitelist struct {
	Mode    WhitelistMode     `json:"mode"`    // 当前生效的模式
	Enabled bool              `json:"enabled"` // 是否启用
	Entries []*WhitelistEntry `json:"entries"` // 条目列表
	System  []string          `json:"system"`  // 可用于登录的系统账号（供前端下拉）
}
