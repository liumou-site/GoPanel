// Request.go 配置路径域的写操作请求体（入参）。
package configpath

// SaveRequest 保存自定义路径的请求体
type SaveRequest struct {
	NginxConfig     string `json:"nginx_config"`     // nginx 配置目录（空 = 取消自定义）
	NginxHTML       string `json:"nginx_html"`       // nginx 站点根目录（空 = 取消自定义）
	OpenRestyConfig string `json:"openresty_config"` // openresty 配置目录（空 = 取消自定义）
	OpenRestyHTML   string `json:"openresty_html"`   // openresty 站点根目录（空 = 取消自定义）
	CaddyConfig     string `json:"caddy_config"`     // caddy 配置目录（空 = 取消自定义）
	CaddyHTML       string `json:"caddy_html"`       // caddy 站点根目录（空 = 取消自定义）
	AutoDetect      *bool  `json:"auto_detect"`      // 可选：同步设置自动探测开关
}
