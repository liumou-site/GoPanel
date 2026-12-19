// feature_guard.go 堡垒机功能开关路由门禁。
//
// 开关只能经宿主机后台终端修改配置文件（[bastion] enabled），网页端与 API
// 不提供修改入口。关闭时除 /bastion/status（只返回开关状态与开启指引）外，
// 全部堡垒机接口与 WebSocket 终端统一返回 403，避免被用于横向连接。
package bastion

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// featureGuard 功能关闭时中止请求并返回宿主机终端修改指引。
func featureGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := bastion.RequireFeatureEnabled(); err != nil {
			response.ErrorResponse(c, http.StatusForbidden, err.Error())
			c.Abort()
			return
		}
		c.Next()
	}
}
