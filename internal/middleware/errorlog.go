// 错误日志中间件：收集 handler 通过 c.Error 追加的错误并结构化落日志。
//
// 背景：gin 的 c.Error(err) 只把错误挂到 Context.Errors 列表，
// gin.Logger 不会输出它——handler 内「c.Error + 返回统一错误信封」的
// 模式此前在服务端日志中完全无痕，线上问题（如数据库管理页加载失败）
// 只能靠前端报错文案盲猜。本中间件在请求结束后统一输出：
//
//	level=warn message="handler 错误" request_id=... method=... path=... status=... error=...
//
// 级别按响应状态码分级，与 response.logError 的口径一致：5xx 是「需要调查的
// 问题」记 error；4xx 是「正常业务分支」（参数不合法、资源不存在、未登录）
// 记 warn。此前这里一律记 error，导致客户端传错一个字段就在错误日志里刷出
// 一条与服务端故障同级的记录，把真正的故障淹掉。
//
// request_id 与响应头/前端控制台一致，可直接按 id 双向关联排查。
package middleware

import (
	"net/http"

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
		status := c.Writer.Status()
		logFn := logger.Warn
		if status >= http.StatusInternalServerError {
			logFn = logger.Error
		}
		base := []zap.Field{
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.String(`method`, c.Request.Method),
			zap.String(`path`, c.Request.URL.Path),
			zap.String(`query`, c.Request.URL.RawQuery),
			zap.Int(`status`, status),
			zap.String(`client_ip`, c.ClientIP()),
		}
		for _, e := range c.Errors {
			fields := append(append([]zap.Field{}, base...), zap.Error(e.Err))
			logFn(`handler 错误: `+e.Err.Error(), fields...)
		}
	}
}
