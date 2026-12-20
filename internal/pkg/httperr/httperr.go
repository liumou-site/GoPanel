// Package httperr 统一 HTTP 错误响应：服务端内部错误只返回通用提示，
// 具体根因通过 c.Error 进入结构化错误日志，避免把 SQL、路径、依赖地址等
// 内部实现细节泄露给客户端。
package httperr

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// InternalMessage 对外统一的 5xx 文案。
const InternalMessage = `服务内部错误，请稍后重试`

// Internal 记录内部错误并返回统一的 500 响应。
func Internal(c *gin.Context, err error) {
	if err != nil {
		_ = c.Error(err)
	}
	response.ServerError(c, InternalMessage)
}
