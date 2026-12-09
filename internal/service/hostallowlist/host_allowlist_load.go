// host_allowlist_load.go 白名单的懒加载与失败重试。
//
// 从 host_allowlist.go 拆出（单文件行数上限）：加载时机与重试策略是
// 「准入控制能否生效」的关键，单独放一处便于核对。
package hostallowlist

import "time"

// ensureLoaded 首次访问时从 KV 加载配置；失败按固定间隔重试。
//
// 失败不能永久放弃：数据库晚于服务就绪（或短暂抖动）时，白名单一旦
// 被判为「未启用」就是 fail-open，后续请求全部放行。也不能用 sync.Once
// ——第一次尝试失败后 Once 已被消费，整个进程生命周期都不会再加载。
func ensureLoaded() {
	mu.RLock()
	ready := loaded
	last := lastTry
	mu.RUnlock()
	if ready || time.Since(last) < loadRetryInterval {
		return
	}
	mu.Lock()
	if loaded || time.Since(lastTry) < loadRetryInterval {
		mu.Unlock()
		return
	}
	lastTry = time.Now()
	mu.Unlock()
	Svc.Reload()
}
