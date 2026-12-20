// operation_log.go 操作日志采集中间件。
//
// 采集口径（与 service/operationlog 的分工）：
//   - 本中间件只判断「这个请求该不该记」，并把请求维度的事实（方法、路由
//     模板、状态码、来源、耗时、账号）打包成 Entry；
//   - 落库、字段补齐、用户名解析由 service 负责（异步，不拖慢响应）；
//   - 登录链路（成功/失败/验证码/锁定）由登录 handler 精确记录，这里跳过，
//     否则同一件事会出现「中间件一条 + handler 一条」的重复噪音。
//
// 挂在鉴权中间件**之后**：那时 ctx 里才有登录用户，401 的场景由
// AuthRequired 自己写拦截记录（见 auth.go 的 blockAction）。
package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
)

// OperationLog 操作日志采集（写方法才记录）。
func OperationLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		if !operationlog.IsWriteMethod(method) {
			c.Next()
			return
		}
		start := time.Now()
		c.Next()
		// 路由模板在 c.Next() 之后才有值（gin 先匹配再进 handler）
		route := c.FullPath()
		if strings.Compare(route, ``) == 0 {
			route = c.Request.URL.Path
		}
		if operationlog.SkipPath(route) {
			return
		}
		status := c.Writer.Status()
		operationlog.Svc().Record(operationlog.Entry{
			Category:  ngingdata.OperationCategoryWrite,
			Action:    operationlog.InferAction(method, route),
			UserID:    c.GetString(CtxUserID),
			APIKeyID:  c.GetString(CtxAPIKeyID),
			Method:    method,
			Path:      route,
			Status:    status,
			Message:   resultMessage(c, status),
			IP:        c.ClientIP(),
			UserAgent: c.Request.UserAgent(),
			RequestID: requestid.FromContext(c),
			CostMs:    time.Since(start).Milliseconds(),
		})
	}
}

// RecordBlock 记录一次访问拦截（由鉴权/入口/锁定等中间件调用）。
//
// 拦截不属于「写方法」，因此无法由 OperationLog 自动采集；各拦截点显式
// 调用本函数，审计里才能看到「有人在敲门但没进来」——这正是爆破与探测
// 最值得留痕的部分。
//
// status 由调用方传入而**不读 c.Writer.Status()**：拦截发生在写响应之前，
// 此时 Writer 里还是 200，读出来会把「被拒绝」记成「成功」。
func RecordBlock(c *gin.Context, action, reason string, status int) {
	operationlog.Svc().Record(operationlog.Entry{
		Category:  ngingdata.OperationCategoryBlock,
		Action:    action,
		UserID:    c.GetString(CtxUserID),
		APIKeyID:  c.GetString(CtxAPIKeyID),
		Method:    c.Request.Method,
		Path:      c.Request.URL.Path,
		Status:    status,
		Message:   reason,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		RequestID: requestid.FromContext(c),
	})
}

// resultMessage 从状态码与 handler 错误链提炼一句可读结论。
//
// 优先取 c.Error 的文案（handler 已把「卡在哪一步」写进去，如安全入口
// 校验失败的形式、API Key 失效的具体原因），没有再按状态码给通用结论。
func resultMessage(c *gin.Context, status int) string {
	if len(c.Errors) > 0 {
		return c.Errors.String()
	}
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return ``
	case status == http.StatusUnauthorized:
		return `未登录或会话已过期`
	case status == http.StatusForbidden:
		return `无访问权限`
	case status == http.StatusNotFound:
		return `目标不存在`
	}
	return http.StatusText(status)
}
