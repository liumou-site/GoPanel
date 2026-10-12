// 错误日志中间件：收集 handler 通过 c.Error 追加的错误并结构化落日志。
//
// 背景：gin 的 c.Error(err) 只把错误挂到 Context.Errors 列表，
// gin.Logger 不会输出它——handler 内「c.Error + 返回统一错误信封」的
// 模式此前在服务端日志中完全无痕，线上问题（如数据库管理页加载失败）
// 只能靠前端报错文案盲猜。本中间件在请求结束后统一输出：
//
//	level=error message="handler 错误" request_id=... method=... path=... status=... error=...
//
// request_id 与响应头/前端控制台一致，可直接按 id 双向关联排查。
package middleware

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/requestid"
)

// ErrorLog 错误日志中间件（注册于 requestid 之后、业务路由之前）。
func ErrorLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		base := []zap.Field{
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.String(`method`, c.Request.Method),
			zap.String(`path`, c.Request.URL.Path),
			zap.String(`query`, c.Request.URL.RawQuery),
			zap.Int(`status`, c.Writer.Status()),
			zap.String(`client_ip`, c.ClientIP()),
		}
		for _, e := range c.Errors {
			fields := append(append([]zap.Field{}, base...), zap.Error(e.Err))
			logger.Error(`handler 错误: `+e.Err.Error(), fields...)
		}
	}
}
