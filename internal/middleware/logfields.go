// logfields.go 标准响应库错误日志的宿主字段注入。
//
// 响应库（cnb.cool/liuyi178/library/response）的错误分级日志默认只带
// code / message / request_id / task_id / method / path 标准字段；
// 这里经 SetLogFieldsProvider 注入面板场景的排障上下文：
//   - client_ip：来源地址（经反代时为 gin 按 X-Forwarded-For 的解析结果）；
//   - user_agent：客户端标识（截断 200 字符，防超长 UA 刷爆日志）；
//   - detail：gin 错误链最深一层的根因文本——handler 在返回
//     「参数错误」等对外统一文案前用 c.Error(err) 挂载根因，
//     日志里带出真实原因，避免只有统一文案四个字无从排障。
package middleware

import (
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// SetupResponseLogFields 向标准响应库注册宿主日志字段提供函数。
// 服务启动阶段调用一次；provider 在请求链路内并发执行，只做轻量读取。
func SetupResponseLogFields() {
	response.SetLogFieldsProvider(responseLogFields)
}

// responseLogFields 构造附加日志字段（nil 上下文返回 nil，安全）。
func responseLogFields(c *gin.Context) []slog.Attr {
	if c == nil || c.Request == nil {
		return nil
	}
	fields := []slog.Attr{
		slog.String(`client_ip`, c.ClientIP()),
	}
	if ua := c.Request.UserAgent(); strings.Compare(ua, ``) != 0 {
		if len(ua) > 200 {
			ua = ua[:200]
		}
		fields = append(fields, slog.String(`user_agent`, ua))
	}
	if len(c.Errors) > 0 {
		// 错误链最后一条 = 最深一层根因（与旧 internal/response 口径一致）
		fields = append(fields, slog.String(`detail`, c.Errors[len(c.Errors)-1].Err.Error()))
	}
	return fields
}
