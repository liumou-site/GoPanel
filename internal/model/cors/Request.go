// Request.go CORS 域的写操作请求体（入参）。
package cors

// SaveRequest 管理后台保存跨域设置的请求体
type SaveRequest struct {
	Enabled          bool     `json:"enabled" form:"enabled"`                     // 启用
	AllowOrigins     []string `json:"allow_origins" form:"allow_origins"`         // 允许的源列表
	AllowCredentials bool     `json:"allow_credentials" form:"allow_credentials"` // 是否允许携带凭证
	MaxAge           int      `json:"max_age" form:"max_age"`                     // 预检缓存时间（秒）
}
