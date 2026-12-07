// Request.go SSH 管理域的写操作请求体（入参）。
package ssh

// RootLoginRequest 设置 root 登录权限请求体（POST /ssh/root-login）。
type RootLoginRequest struct {
	Value string `json:"value"` // 档位
}

// LoginModeRequest 设置全局登录方式请求体（POST /ssh/login-mode）。
type LoginModeRequest struct {
	Value string `json:"value"` // 登录方式 password / key-only
}

// WhitelistRequest 设置登录白名单请求体（POST /ssh/whitelist）。
type WhitelistRequest struct {
	Mode    string            `json:"mode"`    // 模式
	Entries []*WhitelistEntry `json:"entries"` // 条目列表
}

// KeyAddRequest 新增公钥请求体（POST /ssh/keys）。
type KeyAddRequest struct {
	User      string `json:"user"`       // 用户名
	PublicKey string `json:"public_key"` // 公钥
}

// ToggleKeyRequest 启用/禁用公钥请求体（POST /ssh/keys/:id/toggle）。
type ToggleKeyRequest struct {
	Disabled *bool `json:"disabled"` // 是否禁用
}

// GenerateKeyRequest 生成密钥对请求体（POST /ssh/keys/generate）。
type GenerateKeyRequest struct {
	Type    string `json:"type"`    // 密钥类型
	Bits    int    `json:"bits"`    // 位数
	Comment string `json:"comment"` // 备注
}

// CreatePrivateKeyRequest 创建私钥请求体（POST /ssh/private-keys）。
type CreatePrivateKeyRequest struct {
	User             string `json:"user"`               // 目标用户（默认 root）
	Name             string `json:"name"`               // 私钥文件名（留空自动命名 id_<type>）
	Type             string `json:"type"`               // ed25519 / rsa / ecdsa（默认 ed25519）
	Bits             int    `json:"bits"`               // RSA 2048~8192、ECDSA 256/384/521
	Comment          string `json:"comment"`            // 公钥注释
	Passphrase       string `json:"passphrase"`         // 私钥口令（留空不加密；非空按 OpenSSH 加密格式落盘）
	InstallPublicKey *bool  `json:"install_public_key"` // 创建后同步把公钥追加进 authorized_keys（省略时默认开启）
}

// ShouldInstallPublicKey 是否同步写入 authorized_keys。
// 未显式传参时默认开启：仅生成私钥不会让目标用户获得登录授权，
// 公钥认证仍会失败；显式传 false 时才跳过。
func (r CreatePrivateKeyRequest) ShouldInstallPublicKey() bool {
	return r.InstallPublicKey == nil || *r.InstallPublicKey
}

// ImportPrivateKeyRequest 导入私钥请求体（POST /ssh/private-keys/import）。
type ImportPrivateKeyRequest struct {
	User             string `json:"user"`               // 目标用户（默认 root）
	Name             string `json:"name"`               // 私钥文件名（留空自动命名 id_imported）
	PrivateKey       string `json:"private_key"`        // 私钥 PEM 文本（必填）
	PublicKey        string `json:"public_key"`         // 可选公钥文本（未提供且私钥未加密时自动派生）
	Comment          string `json:"comment"`            // 备注（写入派生公钥尾部）
	Passphrase       string `json:"passphrase"`         // 可选私钥口令（记录到面板托管，供详情查看 / 复制）
	InstallPublicKey *bool  `json:"install_public_key"` // 导入后同步把公钥追加进 authorized_keys（省略时默认开启）
}

// ShouldInstallPublicKey 是否同步写入 authorized_keys（省略时默认开启）。
func (r ImportPrivateKeyRequest) ShouldInstallPublicKey() bool {
	return r.InstallPublicKey == nil || *r.InstallPublicKey
}

// GuardianEnableRequest 开启 SSH 守护请求体（POST /ssh/guardian/enable）。
// 同时用于「应用参数重启」（POST /ssh/guardian/restart）与「校验」（POST
// /ssh/guardian/validate，忽略 Interval）。Service 与 SourceDir 留空表示该维度
// 按环境自动探测。
type GuardianEnableRequest struct {
	Interval  int    `json:"interval"`   // 检测间隔（秒），<=0 时取默认值 180
	Service   string `json:"service"`    // SSH 服务名（systemd 单元名，可带 .service）
	SourceDir string `json:"source_dir"` // SSH 配置源目录（绝对路径）
}

// TerminalSecurityVerifyRequest 安全码校验 / 签发票据请求体
// （POST /ssh/terminal_security/verify、POST /ssh/terminal_ticket）。
type TerminalSecurityVerifyRequest struct {
	Code string `json:"code"` // 安全码
}

// TerminalSecuritySetRequest 设置或修改宿主机终端安全码请求体
// （POST /ssh/terminal_security）：已设置安全码时 old_code 必填。
type TerminalSecuritySetRequest struct {
	Code    string `json:"code"`     // 新安全码（4-64 位）
	OldCode string `json:"old_code"` // 旧安全码（修改时必填）
}

// GuardianValidateResult 守护自定义配置校验结果（POST /ssh/guardian/validate）。
type GuardianValidateResult struct {
	Valid   bool     `json:"valid"`   // 是否全部通过
	Errors  []string `json:"errors"`  // 未通过项的原因（逐条可读）
	Service string   `json:"service"` // 校验时归一化后的服务名
}
