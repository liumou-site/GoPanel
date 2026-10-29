// cache.go 体检结果短时缓存（避免多端同时刷新时重复 statfs）。
package systemcheck

import (
	"sync"
	"time"
)

// reportCacheTTL 缓存有效期。
const reportCacheTTL = 30 * time.Second

// reportCache 体检结果缓存。
var reportCache = struct {
	mu     sync.Mutex
	report *Report
	at     time.Time
}{}
