// model.go CORS 域的领域结构体说明。
//
// Config 是本域的资源结构体：不落独立数据表，覆盖值存于框架 KV（system.cors）。
package cors

// Config 全局跨域(CORS)配置。
//
// 生效优先级：管理后台覆盖（KV system.cors） > 启动配置 > 内置默认值。
// AllowMethods / AllowHeaders / ExposeHeaders 由服务端按默认值填充，
// 管理后台仅暴露 Enabled / AllowOrigins / AllowCredentials / MaxAge 四项。
type Config struct {
	Enabled          bool     `json:"enabled"`           // 启用
	AllowOrigins     []string `json:"allow_origins"`     // 允许的源列表
	AllowMethods     []string `json:"allow_methods"`     // 允许的方法列表
	AllowHeaders     []string `json:"allow_headers"`     // 允许的请求头列表
	AllowCredentials bool     `json:"allow_credentials"` // 是否允许携带凭证
	ExposeHeaders    []string `json:"expose_headers"`    // 暴露的响应头列表
	MaxAge           int      `json:"max_age"`           // 预检缓存时间（秒）
}
