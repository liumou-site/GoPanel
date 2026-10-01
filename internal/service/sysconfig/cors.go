// cors_service.go 全局跨域(CORS)配置。
//
// 生效优先级：管理后台设置（KV `system.cors`） > 启动配置 > 内置默认值。
//
//   - 启动配置由 SetCORSDefaults 注入（当前后端不提供跨域的启动开关，
//     内置默认值即为关闭；需要跨域请在管理后台本页配置，落库后立即生效）；
//   - 管理后台「跨域设置」页保存的覆盖值持久化到 nging_kv，进程内以内存缓存读取，
//     修改后立即生效、无需重启；
//   - 数据库未就绪时回退启动配置，绝不 panic（保证安装向导阶段不阻断请求）。
//
// 配置结构体见 internal/model/cors.go（corsdata.Config）。
package sysconfig

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	corsdata "cnb.cool/liumou.site/GoPanel/internal/model/cors"

	kvrepo "cnb.cool/liumou.site/GoPanel/internal/repository/kv"
)

func unixNow() uint { return uint(time.Now().Unix()) }

const (
	corsKVKey  = `system.cors`
	corsKVType = `system`
)

// 生效来源
const (
	CORSSourceCustom  = `custom`  // 管理后台覆盖
	CORSSourceDefault = `default` // 启动配置
)

// defaultCORSMethods 未显式配置时放行的请求方法
func defaultCORSMethods() []string {
	return []string{`GET`, `HEAD`, `PUT`, `POST`, `DELETE`, `PATCH`, `OPTIONS`}
}

// corsDefaults 启动配置兜底（默认关闭；可由调用方经 SetCORSDefaults 覆盖）
var corsDefaults = corsdata.Config{
	Enabled:      false,
	AllowOrigins: []string{`*`},
	AllowMethods: defaultCORSMethods(),
}

var (
	corsMu     sync.RWMutex
	corsCache  *corsdata.Config // nil 表示无后台覆盖
	corsLoaded bool
)

// SetCORSDefaults 注入启动配置兜底值（须在 HTTP 服务启动之前调用）
func SetCORSDefaults(cfg corsdata.Config) {
	normalizeCORS(&cfg)
	corsMu.Lock()
	corsDefaults = cfg
	corsCache = nil
	corsLoaded = false
	corsMu.Unlock()
}

// CORSDefaults 返回启动配置兜底值
func CORSDefaults() corsdata.Config {
	corsMu.RLock()
	defer corsMu.RUnlock()
	return corsDefaults
}

// EffectiveCORS 返回当前生效配置：后台覆盖 > 启动配置
func EffectiveCORS() corsdata.Config {
	if override := loadCORSOverride(); override != nil {
		return *override
	}
	return CORSDefaults()
}

// CORSSource 返回当前生效来源：custom（后台覆盖）/ default（启动配置）
func CORSSource() string {
	if loadCORSOverride() != nil {
		return CORSSourceCustom
	}
	return CORSSourceDefault
}

// SaveCORS 保存后台覆盖配置（写入 KV 并刷新内存缓存）
func SaveCORS(cfg corsdata.Config) error {
	normalizeCORS(&cfg)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(corsKVType, corsKVKey, string(raw), `json`); err != nil {
		return err
	}
	stored := cfg
	corsMu.Lock()
	corsCache = &stored
	corsLoaded = true
	corsMu.Unlock()
	return nil
}

// ResetCORS 删除后台覆盖，回退到启动配置
func ResetCORS() error {
	if err := kvrepo.New().DeleteValue(corsKVType, corsKVKey); err != nil {
		return err
	}
	ResetCORSCache()
	return nil
}

// ResetCORSCache 清空内存缓存（配置重载与测试用）
func ResetCORSCache() {
	corsMu.Lock()
	corsCache = nil
	corsLoaded = false
	corsMu.Unlock()
}

// loadCORSOverride 读取后台覆盖配置；无覆盖或数据库未就绪时返回 nil（内存缓存）
func loadCORSOverride() *corsdata.Config {
	corsMu.RLock()
	if corsLoaded {
		cfg := corsCache
		corsMu.RUnlock()
		return cfg
	}
	corsMu.RUnlock()

	corsMu.Lock()
	defer corsMu.Unlock()
	if corsLoaded {
		return corsCache
	}
	corsCache = readCORSOverride()
	corsLoaded = true
	return corsCache
}

// readCORSOverride 从 KV 读取原始 JSON（数据库未就绪/无记录/解析失败均返回 nil）
func readCORSOverride() *corsdata.Config {
	raw, ok, err := kvrepo.New().GetValue(corsKVType, corsKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return nil
	}
	cfg := &corsdata.Config{}
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return nil
	}
	normalizeCORS(cfg)
	return cfg
}

// normalizeCORS 归一化配置：清洗来源/方法列表并回填默认值。
// 安全约束：AllowCredentials 与来源通配符 `*` 互斥——
// 按 CORS 规范，携带凭证的响应不允许使用通配来源，
// 同时出现时强制关闭凭证，避免浏览器直接拒绝整个响应。
func normalizeCORS(c *corsdata.Config) {
	c.AllowOrigins = cleanCORSList(c.AllowOrigins)
	if len(c.AllowOrigins) == 0 {
		c.AllowOrigins = []string{`*`}
	}
	if c.AllowCredentials && containsWildcardOrigin(c.AllowOrigins) {
		c.AllowCredentials = false
	}
	c.AllowMethods = cleanCORSList(c.AllowMethods)
	if len(c.AllowMethods) == 0 {
		c.AllowMethods = defaultCORSMethods()
	}
	c.AllowHeaders = cleanCORSList(c.AllowHeaders)
	c.ExposeHeaders = cleanCORSList(c.ExposeHeaders)
	if c.MaxAge < 0 {
		c.MaxAge = 0
	}
}

// containsWildcardOrigin 来源列表是否含完全通配 `*`（子域通配 `*.example.com` 不影响，
// 中间件会回显具体 Origin，仍可携带凭证）
func containsWildcardOrigin(origins []string) bool {
	for _, o := range origins {
		if o == `*` {
			return true
		}
	}
	return false
}

// cleanCORSList 去空白、去空项并保持顺序
func cleanCORSList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != `` {
			out = append(out, trimmed)
		}
	}
	return out
}
