// cors.go 跨域(CORS)中间件。
//
// 运行时读取 sysconfig.EffectiveCORS()（后台覆盖 > 启动配置），
// 修改后立即生效、无需重启；数据库未就绪时回退启动配置，绝不阻断请求。
package middleware

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig"
)

// CORS 返回跨域中间件（按当前生效配置处理 OPTIONS 预检与响应头）。
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := sysconfig.EffectiveCORS()
		origin := c.GetHeader("Origin")
		if !cfg.Enabled {
			c.Next()
			return
		}
		if strings.Compare(origin, ``) != 0 {
			if allowOrigin(cfg.AllowOrigins, origin) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			} else if allowAny(cfg.AllowOrigins) {
				c.Header("Access-Control-Allow-Origin", "*")
			}
			if cfg.AllowCredentials {
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		}
		if len(cfg.AllowMethods) > 0 {
			c.Header("Access-Control-Allow-Methods", strings.Join(cfg.AllowMethods, ", "))
		}
		if len(cfg.AllowHeaders) > 0 {
			c.Header("Access-Control-Allow-Headers", strings.Join(cfg.AllowHeaders, ", "))
		}
		if len(cfg.ExposeHeaders) > 0 {
			c.Header("Access-Control-Expose-Headers", strings.Join(cfg.ExposeHeaders, ", "))
		}
		if cfg.MaxAge > 0 {
			c.Header("Access-Control-Max-Age", strconv.Itoa(cfg.MaxAge))
		}
		if strings.EqualFold(c.Request.Method, http.MethodOptions) {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// allowOrigin 判断指定来源是否在允许列表内（含通配子域匹配）。
//
// Origin 先解析为 URL 再按主机名比较，不做整串后缀匹配：
//   - 通配项 `*.example.com` 只匹配 example.com 的真正子域（主机名点边界后缀）；
//   - 精确项支持完整来源（`https://example.com` / `http://localhost:3000`）与裸主机名；
//   - 仅接受 http/https、拒绝带 userinfo 的畸形来源。
func allowOrigin(origins []string, origin string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u == nil || strings.Compare(u.Host, ``) == 0 || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if strings.Compare(scheme, `http`) != 0 && strings.Compare(scheme, `https`) != 0 {
		return false
	}
	host := strings.ToLower(u.Host)
	hostname := strings.ToLower(u.Hostname())
	for _, raw := range origins {
		allowed := strings.ToLower(strings.TrimSpace(raw))
		if strings.Compare(allowed, ``) == 0 {
			continue
		}
		if strings.Compare(allowed, `*`) == 0 {
			return true
		}
		if strings.HasPrefix(allowed, `*.`) {
			domain := allowed[1:] // ".example.com"
			if strings.HasSuffix(hostname, domain) && len(hostname) > len(domain) {
				return true
			}
			continue
		}
		if strings.Contains(allowed, `://`) {
			if strings.Compare(allowed, scheme+`://`+host) == 0 {
				return true
			}
			continue
		}
		if strings.Compare(allowed, host) == 0 || strings.Compare(allowed, hostname) == 0 {
			return true
		}
	}
	return false
}

func allowAny(origins []string) bool {
	for _, o := range origins {
		if strings.Compare(o, `*`) == 0 {
			return true
		}
	}
	return false
}
