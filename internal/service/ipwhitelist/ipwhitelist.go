// Package ipwhitelist IP 白名单（KV 存储 + 内存规则）。
//
// 迁移自 backend/middleware/ip_whitelist.go：去掉 echo/route 依赖，
// 提供 LoadEntries/SaveEntries/IsAllowed 与内存规则加载；gin 中间件见 internal/middleware。
package ipwhitelist

import (
	"encoding/json"
	"net"
	"strings"
	"sync"
	"time"

	log "cnb.cool/liumou178/GoPanel/internal/log"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"

	"go.uber.org/zap"
)

const (
	kvKey  = `system.ip_whitelist`
	kvType = `system`
)

// Entry 白名单条目。
type Entry struct {
	IP      string `json:"ip"`      // IP 或 CIDR 网段
	Remark  string `json:"remark"`  // 备注
	Created int64  `json:"created"` // 创建时间戳（秒）
}

type ipRule struct {
	ip    net.IP     // 单 IP 规则（CIDR 时为 nil）
	ipNet *net.IPNet // 网段规则（单 IP 时为 nil）
}

var (
	mu      sync.RWMutex
	rules   []ipRule
	loaded  bool
	lastTry time.Time // 最近一次加载尝试时间（失败后退避，避免每请求打库）
)

// loadRetryInterval 加载失败后的重试间隔：数据库故障期间不能每个请求都去试一次。
const loadRetryInterval = 3 * time.Second

// ExemptPrefixes 白名单放行前缀：仅健康检查（无敏感信息，供负载均衡与
// 监控探活）。白名单非空时其余全部路径——含登录页、静态资源与业务接口——
// 仅名单内 IP 可访问；历史版本的 /login /setup /logout 为旧后端路由，
// 已不存在于当前路由表，不再豁免。
var ExemptPrefixes = []string{`/healthz`}

// LoadEntries 从 KV 读取白名单条目（数据库未就绪时返回错误而非 panic）。
func LoadEntries() ([]Entry, error) {
	raw, ok, err := kvrepo.New().GetValue(kvType, kvKey)
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
	if ok && len(raw) > 0 {
		if jerr := json.Unmarshal([]byte(raw), &entries); jerr != nil {
			return nil, jerr
		}
	}
	return entries, nil
}

// SaveEntries 保存白名单条目并刷新内存缓存。
func SaveEntries(entries []Entry) error {
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(kvType, kvKey, string(raw), `json`); err != nil {
		return err
	}
	Reload()
	return nil
}

// Reload 从 KV 重新加载白名单到内存缓存。
func Reload() {
	mu.Lock()
	lastTry = time.Now()
	mu.Unlock()
	entries, err := LoadEntries()
	if err != nil {
		log.Warn("ip_whitelist 加载失败（数据库可能尚未连接）", zap.Error(err))
		return
	}
	mu.Lock()
	rules = parseRules(entries)
	loaded = true
	mu.Unlock()
}

// ReloadIfNeeded 未加载时按固定间隔重试（中间件热路径调用，避免每请求查库）。
func ReloadIfNeeded() {
	mu.RLock()
	ready, last := loaded, lastTry
	mu.RUnlock()
	if ready || time.Since(last) < loadRetryInterval {
		return
	}
	Reload()
}

// parseRules 把条目解析为内存规则。
func parseRules(entries []Entry) []ipRule {
	rs := make([]ipRule, 0, len(entries))
	for _, e := range entries {
		rule := ipRule{}
		if strings.Contains(e.IP, `/`) {
			if _, ipnet, err := net.ParseCIDR(e.IP); err == nil {
				rule.ipNet = ipnet
			}
		} else {
			rule.ip = net.ParseIP(strings.TrimSpace(e.IP))
		}
		rs = append(rs, rule)
	}
	return rs
}

// listRules 返回内存规则快照。
func listRules() []ipRule {
	mu.RLock()
	defer mu.RUnlock()
	return rules
}

// IsLoaded 是否已加载过白名单。
func IsLoaded() bool {
	mu.RLock()
	defer mu.RUnlock()
	return loaded
}

// IsAllowed 判断客户端 IP 是否在白名单内（空名单放行）。
func IsAllowed(clientIP string) bool {
	return isAllowed(clientIP, listRules())
}

func isAllowed(clientIP string, rs []ipRule) bool {
	if len(rs) == 0 {
		return true
	}
	parsed := net.ParseIP(clientIP)
	if parsed == nil {
		return false
	}
	for _, r := range rs {
		if r.ipNet != nil {
			if r.ipNet.Contains(parsed) {
				return true
			}
		} else if r.ip != nil && r.ip.Equal(parsed) {
			return true
		}
	}
	return false
}

// IsExemptPath 判断路径是否豁免白名单。
func IsExemptPath(path string) bool {
	for _, p := range ExemptPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}
