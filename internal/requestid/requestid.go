// Package requestid 请求追踪：为每个请求生成 / 透传 X-Request-ID。
//
// 参照 NNIPMS 项目（pkg/requestid）的实现：
//   - 请求已携带 X-Request-ID 时原样透传（网关/调用方追踪链保持不断）；
//   - 未携带时生成 16 字节随机 hex；
//   - 同时写入 gin.Context 与响应头，供 internal/response 填充标准信封的
//     request_id 字段（前端据此把接口报错与后端结构化日志按同一 id 关联）。
//
// 独立成包的原因：internal/response 与 internal/middleware 都需要引用，
// 放在其中任何一方都会形成循环依赖。
package requestid

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// RequestIDHeader 请求 ID 的 HTTP 头名称
	RequestIDHeader = `X-Request-ID`
	// RequestIDContextKey 请求 ID 在 gin.Context 中的键名
	RequestIDContextKey = `request_id`
)

// Generate 生成唯一请求 ID（16 字节随机数 hex）。
func Generate() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Middleware 请求 ID 中间件（透传或生成，写上下文与响应头）。
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader(RequestIDHeader)
		if strings.Compare(rid, ``) == 0 {
			rid = Generate()
		}
		c.Set(RequestIDContextKey, rid)
		c.Header(RequestIDHeader, rid)
		c.Next()
	}
}

// FromContext 从 gin.Context 读取请求 ID（未经过中间件时返回空串）。
func FromContext(c *gin.Context) string {
	if v, exists := c.Get(RequestIDContextKey); exists {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ``
}
