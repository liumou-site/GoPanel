// Responses.go 登录/入口域的读操作响应体（出参）。
package auth

// LoginResponse 登录响应。
type LoginResponse struct {
	Token    string `json:"token"`    // 访问令牌
	Username string `json:"username"` // 登录用户名
	Name     string `json:"name"`     // 显示名称
}

// CaptchaResponse 图形验证码响应（GET /auth/captcha）。
type CaptchaResponse struct {
	CaptchaType  string `json:"captchaType"`  // 验证码类型
	CaptchaName  string `json:"captchaName"`  // 验证码名称
	CaptchaIdent string `json:"captchaIdent"` // 验证码标识
	CaptchaID    string `json:"captchaID"`    // 验证码ID（提交时回传）
	CaptchaURL   string `json:"captchaURL"`   // 验证码图片URL
	Image        string `json:"image"`        // Base64 编码的验证码图片
}

// SM2KeyResponse SM2 公钥与环境密钥响应（GET /auth/sm2-key）。
type SM2KeyResponse struct {
	PublicKey string `json:"publicKey"` // SM2 公钥（PEM 格式）
	EnvKey    string `json:"envKey"`    // 环境密钥（用于前端加密会话数据）
}

// LoginBgResponse 登录页背景响应（GET /auth/login-bg；未配置或未启用时 on=false）。
//
// 图片地址在前端分两种用法：source=url 时 url 是管理员填的外链（可能跨域），
// source=upload 时 url 是本站的 /api/auth/login-bg/image 接口地址。
type LoginBgResponse struct {
	On     bool   `json:"on"`               // 是否启用登录页背景
	URL    string `json:"url,omitempty"`    // 背景图片地址
	Source string `json:"source,omitempty"` // 背景来源 url=外链 / upload=上传
	Mask   int    `json:"mask,omitempty"`   // 遮罩浓度（0-100）
}

// EntryResponse 入口状态响应（GET /auth/entry）。
type EntryResponse struct {
	Installed  bool   `json:"installed"`  // 是否已完成安装
	SetupPath  string `json:"setupPath"`  // 安全入口路径
	DBType     string `json:"dbType"`     // 数据库类型（mysql/sqlite）
	DBDatabase string `json:"dbDatabase"` // 数据库名称
	Enabled    bool   `json:"enabled"`    // 安全入口是否启用
}

// SafeEntryGuideDeploy 安全入口引导页的部署方式信息。
type SafeEntryGuideDeploy struct {
	Kind        string `json:"kind"`        // 部署方式标识
	Label       string `json:"label"`       // 部署方式展示名
	BinaryName  string `json:"binaryName"`  // 面板二进制文件名
	BinaryPath  string `json:"binaryPath"`  // 面板二进制路径
	WorkDir     string `json:"workDir"`     // 面板工作目录
	ConfigFile  string `json:"configFile"`  // 面板配置文件路径
	InContainer bool   `json:"inContainer"` // 是否运行在容器中
}

// SafeEntryGuideStep 安全入口引导页的操作步骤。
type SafeEntryGuideStep struct {
	Title       string   `json:"title"`       // 步骤标题
	Description string   `json:"description"` // 步骤说明
	Commands    []string `json:"commands"`    // 操作命令列表
}

// SafeEntryGuideResponse 安全入口引导页文案响应（GET /auth/safe-entry-guide）。
type SafeEntryGuideResponse struct {
	Title       string               `json:"title"`       // 引导页标题
	Description string               `json:"description"` // 引导页描述
	Deploy      SafeEntryGuideDeploy `json:"deploy"`      // 部署方式信息
	Steps       []SafeEntryGuideStep `json:"steps"`       // 操作步骤列表
	ExtraTips   []string             `json:"extraTips"`   // 额外提示
}
