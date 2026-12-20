// Package httperr 统一 HTTP 错误响应：服务端内部错误返回可定位的原因类别，
// 文件路径、URL 路径、凭据等实现细节会被脱敏，具体根因仍通过 c.Error 进入结构化错误日志。
package httperr

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// InternalMessage 缺省错误动作文案（不带具体原因时使用）。
const InternalMessage = `请求处理失败`

// Internal 记录内部错误并返回带有脱敏原因的 500 响应。
func Internal(c *gin.Context, err error) {
	Failure(c, InternalMessage, err)
}

// Failure 记录错误并返回「动作 + 脱敏原因」的 500 响应。
// 不暴露实际文件路径，但会保留可帮助定位问题的原因（权限不足、连接被拒绝、请求超时、Docker 不可达等）。
func Failure(c *gin.Context, action string, err error) {
	recordError(c, err)
	response.ServerError(c, Message(action, err))
}

func recordError(c *gin.Context, err error) {
	if c == nil || err == nil {
		return
	}
	msg := err.Error()
	for _, e := range c.Errors {
		if e != nil && e.Err != nil && e.Err.Error() == msg {
			return
		}
	}
	_ = c.Error(err)
}

// Message 生成 500 错误文案。
func Message(action string, err error) string {
	action = strings.TrimSpace(action)
	if action == "" {
		action = InternalMessage
	}
	reason := Reason(err)
	if reason == "" {
		return action
	}
	if strings.Contains(reason, action) {
		return reason
	}
	return action + ": " + reason
}
