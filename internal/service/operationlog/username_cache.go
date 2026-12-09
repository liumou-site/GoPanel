// username_cache.go 审计日志的用户名解析缓存。
//
// 为什么需要：操作日志的写入是单协程串行的，每条记录都去查一次用户表
// （登录失败还会带上攻击者随便填的用户名），写入高峰时用户名查询会先于
// 落库成为瓶颈，队列（1024）被填满后审计记录就会被丢弃。
// 用户名几乎不变，短 TTL + 容量上限的进程内缓存足够。
package operationlog

import (
	"strings"
	"sync"
	"time"
)

const (
	// usernameCacheTTL 缓存有效期（改名 / 禁用会在一个 TTL 内生效）。
	usernameCacheTTL = 5 * time.Minute
	// usernameCacheMax 缓存条目上限（超过后先清过期项，再淘汰任意一项）。
	usernameCacheMax = 1024
)

type usernameEntry struct {
	name string    // 解析出的用户名
	at   time.Time // 写入时间
}

var usernameStore = struct {
	mu   sync.Mutex
	data map[string]usernameEntry
}{data: make(map[string]usernameEntry)}

// cachedUsername 读缓存；未命中或已过期返回 ok=false。
func cachedUsername(id string) (string, bool) {
	usernameStore.mu.Lock()
	defer usernameStore.mu.Unlock()
	entry, ok := usernameStore.data[id]
	if !ok || time.Since(entry.at) >= usernameCacheTTL {
		return ``, false
	}
	return entry.name, true
}

// cacheUsername 写缓存（容量满时先清过期项，再淘汰任意一项）。
func cacheUsername(id, name string) {
	usernameStore.mu.Lock()
	defer usernameStore.mu.Unlock()
	if len(usernameStore.data) >= usernameCacheMax {
		now := time.Now()
		for key, entry := range usernameStore.data {
			if now.Sub(entry.at) >= usernameCacheTTL {
				delete(usernameStore.data, key)
			}
		}
	}
	if len(usernameStore.data) >= usernameCacheMax {
		for key := range usernameStore.data {
			delete(usernameStore.data, key)
			break
		}
	}
	usernameStore.data[id] = usernameEntry{name: name, at: time.Now()}
}

// resolveUsername 把鉴权上下文里的用户 ID 解析为用户名。
//
// 面板的会话 / 令牌都以用户名为 ID 签发（auth.SessionUserID），多数情况
// 原样返回；解析失败（如 API Key 通道的标识）就保留原值，宁可记一个陌生
// 标识，也不要丢掉这条审计记录。结果进短 TTL 缓存，避免单写协程里每条
// 审计都查一次用户表。
func (s *Service) resolveUsername(id string) string {
	id = strings.TrimSpace(id)
	if strings.Compare(id, ``) == 0 {
		return ``
	}
	if name, ok := cachedUsername(id); ok {
		return name
	}
	name := truncate(id, 60)
	if s.users != nil {
		if u, err := s.users.GetByUsername(id); err == nil && u != nil {
			name = truncate(u.Username, 60)
		}
	}
	cacheUsername(id, name)
	return name
}
