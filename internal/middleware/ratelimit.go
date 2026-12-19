// ratelimit.go 按客户端 IP 的固定窗口限流（内存实现，无外部依赖）。
//
// 用途：无会话、无鉴权的公开端点（如节点接入申请）防止被刷库 / 通知轰炸。
// 计数按窗口过期惰性清理，条目数有上限，避免被伪造源 IP 打爆内存。
package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// rateLimitMaxBuckets 计数表条目上限：超出后清空过期项；仍满则拒绝新 IP（宁可误伤也不无限增长）。
const rateLimitMaxBuckets = 10000

// RateLimit 按客户端 IP 限流：window 内最多放行 limit 次请求，超出返回 429。
// limit <= 0 或 window <= 0 时不限流（直接放行）。
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	if limit <= 0 || window <= 0 {
		return func(c *gin.Context) { c.Next() }
	}
	type bucket struct {
		count int       // 当前窗口内已放行次数
		reset time.Time // 窗口重置时间
	}
	var (
		mu        sync.Mutex
		buckets   = make(map[string]*bucket)
		lastClean time.Time
	)
	return func(c *gin.Context) {
		now := time.Now()
		ip := c.ClientIP()
		mu.Lock()
		if now.Sub(lastClean) >= window {
			for k, b := range buckets {
				if now.After(b.reset) {
					delete(buckets, k)
				}
			}
			lastClean = now
		}
		b, ok := buckets[ip]
		if !ok || now.After(b.reset) {
			if !ok && len(buckets) >= rateLimitMaxBuckets {
				mu.Unlock()
				_ = c.Error(fmt.Errorf(`限流计数表已满，拒绝新来源请求`))
				response.ErrorResponse(c, http.StatusTooManyRequests, `请求过于频繁，请稍后再试`)
				c.Abort()
				return
			}
			b = &bucket{reset: now.Add(window)}
			buckets[ip] = b
		}
		b.count++
		allowed := b.count <= limit
		mu.Unlock()
		if !allowed {
			_ = c.Error(fmt.Errorf(`请求过于频繁：同一 IP 在 %s 内已超过 %d 次`, window.String(), limit))
			response.ErrorResponse(c, http.StatusTooManyRequests, `请求过于频繁，请稍后再试`)
			c.Abort()
			return
		}
		c.Next()
	}
}
