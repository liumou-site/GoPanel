package middleware

// ginzap.go 访问日志与 panic 恢复的 zap 结构化实现。
//
// 取代 gin.Logger() / gin.Recovery() 的默认文本输出：访问日志、panic 堆栈
// 全部走统一 logger（JSON 字段），与业务日志在同一检索链路里，
// 可按 request_id 与 response 信封、错误日志互相关联。

import (
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/requestid"
)

// statusType 按响应码分级：5xx 为 error，4xx 为 warn，其余 info。
func statusType(status int) (zap.Field, func(string, ...zap.Field)) {
	switch {
	case status >= 500:
		return zap.Int(`status`, status), logger.Error
	case status >= 400:
		return zap.Int(`status`, status), logger.Warn
	default:
		return zap.Int(`status`, status), logger.Info
	}
}

// AccessLog 访问日志中间件（zap 结构化输出）。
// 字段：request_id / method / path / query / status / latency / client_ip /
// user_agent / error（handler 经 c.Error 挂载的首条错误）。
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery
		c.Next()

		statusField, logFn := statusType(c.Writer.Status())
		fields := []zap.Field{
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.String(`method`, c.Request.Method),
			zap.String(`path`, path),
			statusField,
			zap.Duration(`latency`, time.Since(start)),
			zap.String(`client_ip`, c.ClientIP()),
		}
		if query != `` {
			fields = append(fields, zap.String(`query`, query))
		}
		if ua := c.Request.UserAgent(); ua != `` {
			fields = append(fields, zap.String(`user_agent`, ua))
		}
		// gin 错误链首条：handler 通过 c.Error 挂载的根因，与响应信封 detail 同源
		if len(c.Errors) > 0 {
			fields = append(fields, zap.String(`error`, c.Errors[0].Err.Error()))
		}
		logFn(`HTTP请求`, fields...)
	}
}

// PanicRecovery panic 恢复中间件（zap 记录堆栈，返回 500）。
// 与 gin.Recovery() 语义一致，区别是现场走结构化日志而非 stderr 文本。
func PanicRecovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error(`HTTP处理panic`,
					zap.String(`request_id`, requestid.FromContext(c)),
					zap.String(`method`, c.Request.Method),
					zap.String(`path`, c.Request.URL.Path),
					zap.Any(`panic`, rec),
					zap.ByteString(`stack`, debug.Stack()))
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	}
}
