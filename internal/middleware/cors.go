// cors.go 跨域(CORS)中间件。
//
// 运行时读取 sysconfig.EffectiveCORS()（后台覆盖 > 启动配置），
// 修改后立即生效、无需重启；数据库未就绪时回退启动配置，绝不阻断请求。
package middleware

import (
	"net/http"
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
func allowOrigin(origins []string, origin string) bool {
	for _, allowed := range origins {
		if strings.Compare(allowed, `*`) == 0 {
			return true
		}
		if strings.EqualFold(allowed, origin) {
			return true
		}
		if strings.HasPrefix(allowed, `*.`) {
			domain := strings.TrimPrefix(allowed, `*`)
			if strings.HasSuffix(strings.ToLower(origin), strings.ToLower(domain)) {
				return true
			}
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
