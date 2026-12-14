// login_bg.go 登录页背景设置（系统设置「登录背景」组）的领域结构体。
//
// 配置持久化于框架 KV（`system.login_bg`），与自定义 DNS 同一机制；
// 背景图有两种来源：外链 URL（source=url）与面板本地上传（source=upload，
// 文件落盘 data/settings/login-bg/，经 /api/auth/login-bg/image 匿名读取）。
package settings

// 背景来源标识。
const (
	// LoginBgSourceURL 外链地址（前端直接用该 URL 渲染）
	LoginBgSourceURL = `url`
	// LoginBgSourceUpload 面板本地上传（前端用固定接口地址渲染）
	LoginBgSourceUpload = `upload`
)

// LoginBgSettings 登录页背景配置（保存于 KV `system.login_bg`）。
type LoginBgSettings struct {
	// Enabled 是否启用自定义登录背景
	Enabled bool `json:"enabled"`
	// Source 背景来源：url=外链 / upload=本地上传
	Source string `json:"source"`
	// URL 外链地址（source=url 时有效）
	URL string `json:"url"`
	// File 上传文件在配置目录内的相对文件名（source=upload 时有效）
	File string `json:"file"`
	// Mask 表单区域遮罩浓度（0-100，越大背景越暗、文字越清晰）
	Mask int `json:"mask"`
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// LoginBgSaveRequest 保存登录背景配置的请求体
// （POST /manager/settings/login-bg，不含文件上传）。
type LoginBgSaveRequest struct {
	// Enabled 是否启用自定义登录背景
	Enabled bool `json:"enabled"`
	// Source 背景来源：url=外链 / upload=本地上传
	Source string `json:"source"`
	// URL source=url 时的图片地址（http/https 或站内绝对路径）
	URL string `json:"url"`
	// Mask 遮罩浓度（0-100）
	Mask int `json:"mask"`
}

// LoginBgStateResponse 登录背景状态视图（GET /manager/settings/login-bg）。
type LoginBgStateResponse struct {
	// Settings 已保存的配置
	Settings LoginBgSettings `json:"settings"`
	// EffectiveURL 当前实际生效的图片地址（未启用或未配置时为空）
	EffectiveURL string `json:"effective_url"`
	// FileName 已上传文件名（source=upload 时非空）
	FileName string `json:"file_name"`
	// FileSize 已上传文件大小（字节，未上传为 0）
	FileSize int64 `json:"file_size"`
	// Warnings 环境提示（如上传目录不可写）
	Warnings []string `json:"warnings"`
}

// LoginBgUploadResponse 上传背景图的结果（POST /manager/settings/login-bg/upload）。
type LoginBgUploadResponse struct {
	// FileName 落盘文件名
	FileName string `json:"file_name"`
	// Size 文件大小（字节）
	Size int64 `json:"size"`
	// URL 前端可直接渲染的地址（固定接口地址 + 缓存戳）
	URL string `json:"url"`
}

// LoginBgUploadResult 登录背景上传结果（含最新状态，免去二次查询）。
type LoginBgUploadResult struct {
	Upload *LoginBgUploadResponse `json:"upload"` // 本次上传结果
	State  *LoginBgStateResponse  `json:"state"`  // 上传后的完整状态
}
