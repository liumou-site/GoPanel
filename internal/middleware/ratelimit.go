// ratelimit.go 按客户端 IP / 自定义键的固定窗口限流（内存实现，无外部依赖）。
//
// 用途：无会话、无鉴权的公开端点（登录、验证码、安装向导、节点接入申请等）
// 防止被刷库 / 通知轰炸 / 暴力破解。计数按窗口过期惰性清理，条目数有上限，
// 避免被伪造源 IP 打爆内存。多实例部署需配合网关限流使用。
package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// rateLimitMaxBuckets 计数表条目上限：超出后清空过期项；仍满则拒绝新来源（宁可误伤也不无限增长）。
const rateLimitMaxBuckets = 10000

type rateBucket struct {
	count int       // 当前窗口内已放行次数
	reset time.Time // 窗口重置时间
}

// KeyLimiter 按任意键限流的固定窗口计数器（线程安全，可跨请求/中间件复用）。
type KeyLimiter struct {
	limit     int
	window    time.Duration
	mu        sync.Mutex
	buckets   map[string]*rateBucket
	lastClean time.Time
}

// NewKeyLimiter 创建按 key 计数的限流器；limit<=0 或 window<=0 时始终放行。
func NewKeyLimiter(limit int, window time.Duration) *KeyLimiter {
	return &KeyLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]*rateBucket),
	}
}

// Allow 判断 key 本次请求是否允许通过。
func (l *KeyLimiter) Allow(key string) bool {
	if l == nil || l.limit <= 0 || l.window <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = make(map[string]*rateBucket)
	}
	if now.Sub(l.lastClean) >= l.window {
		for k, b := range l.buckets {
			if now.After(b.reset) {
				delete(l.buckets, k)
			}
		}
		l.lastClean = now
	}
	b, ok := l.buckets[key]
	if !ok || now.After(b.reset) {
		if !ok && len(l.buckets) >= rateLimitMaxBuckets {
			return false
		}
		b = &rateBucket{reset: now.Add(l.window)}
		l.buckets[key] = b
	}
	b.count++
	return b.count <= l.limit
}

// Reset 清空指定 key 的计数（如登录成功后清除失败计数）。
func (l *KeyLimiter) Reset(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	delete(l.buckets, key)
	l.mu.Unlock()
}

// RateLimit 按客户端 IP 限流：window 内最多放行 limit 次请求，超出返回 429。
// limit <= 0 或 window <= 0 时不限流（直接放行）。
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	return RateLimitKeyed(limit, window, func(c *gin.Context) string { return c.ClientIP() })
}

// RateLimitKeyed 按自定义 key 限流（如登录接口按 IP+用户名 组合计数）。
func RateLimitKeyed(limit int, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	if limit <= 0 || window <= 0 {
		return func(c *gin.Context) { c.Next() }
	}
	limiter := NewKeyLimiter(limit, window)
	return func(c *gin.Context) {
		key := ``
		if keyFn != nil {
			key = keyFn(c)
		}
		if !limiter.Allow(key) {
			_ = c.Error(fmt.Errorf(`请求过于频繁：在 %s 内已超过 %d 次`, window.String(), limit))
			response.ErrorResponse(c, http.StatusTooManyRequests, `请求过于频繁，请稍后再试`)
			c.Abort()
			return
		}
		c.Next()
	}
}
