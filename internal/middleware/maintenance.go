// maintenance.go 维护模式拦截：全量数据恢复期间阻止写请求进入业务处理。
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/maintenance"
	"cnb.cool/liuyi178/library/response"
)

// MaintenanceGuard 维护模式开启时拒绝所有非只读请求（GET/HEAD/OPTIONS 放行），
// 防止整库恢复过程中并发写入旧数据库连接造成数据覆盖或撕裂。
func MaintenanceGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !maintenance.Active() {
			c.Next()
			return
		}
		switch strings.ToUpper(c.Request.Method) {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		default:
			_ = c.Error(errors.New(`维护模式：全量数据恢复中，拒绝写请求`))
			response.ErrorResponse(c, http.StatusServiceUnavailable, "系统正在执行全量数据恢复，暂时进入维护模式，请稍后重启面板")
			c.Abort()
		}
	}
}
