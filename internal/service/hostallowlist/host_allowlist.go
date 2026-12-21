// Package hostallowlist 访问 URL 白名单（KV 存储 + 内存缓存）。
//
// 语义：面板以二进制直接运行在宿主机上，监听端口可被任意来源访问。
// 开启访问白名单后，仅白名单内的 Host（域名/主机名/IP）与回环地址
// 可以访问面板；其他来源（例如直接用服务器公网 IP / 局域网 IP 访问）
// 一律返回 403。
//
// 存储位置为 gopanel_kv 数据表（与安全入口 / IP 白名单同一机制）；
// 内存缓存避免中间件每次请求都查库。数据库未就绪（安装向导阶段）
// 时按「未启用」处理放行，避免把管理员锁在系统外。
package hostallowlist

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	log "cnb.cool/liumou178/GoPanel/internal/log"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	kvKey  = `system.host_allowlist`
	kvType = `system`
)

// ErrNoValidHost 白名单条目全部非法。
var ErrNoValidHost = errors.New(`白名单条目均为无效主机`)

// Config 访问白名单配置。
type Config struct {
	Enabled   bool     `json:"enabled"`   // 是否启用访问 URL 白名单
	Hosts     []string `json:"hosts"`     // 白名单主机（域名 / IP，不含端口；支持 *. 前缀通配子域）
	UpdatedAt int64    `json:"updatedAt"` // 最近更新时间（Unix 秒）
}

var (
	mu      sync.RWMutex
	cache   Config
	loaded  bool
	lastTry time.Time // 最近一次加载尝试时间（失败后退避，避免每请求打库）
)

// loadRetryInterval 首次加载失败后的重试间隔。
//
// 不能用 sync.Once：数据库未就绪时第一次尝试就失败，Once 已被消费，
// 白名单会在整个进程生命周期内保持「未加载 = 放行」的 fail-open 状态。
const loadRetryInterval = 3 * time.Second

// ExemptPrefixes 白名单放行前缀。
//
//   - /healthz   健康检查（无敏感信息，供负载均衡与监控探活）；
//   - /api/agent 子节点 agent 协议与资源接口：这是**机器对机器**的入口，
//     由主节点反代调用，且主节点按 IP/内网地址访问节点，其 Host 头必然
//     不在节点的访问白名单里（白名单约束的是「人用浏览器从哪个域名进来」）。
//     该入口的鉴权完全由 X-Node-Token 承担（见 middleware.NodeTokenAuth），
//     不因为豁免 Host 校验而放宽。
//
// 除此之外全部路径——含登录页、静态资源与业务接口——启用白名单后
// 仅白名单 Host 与回环地址可访问。
var ExemptPrefixes = []string{`/healthz`, `/api/agent`}

// 服务入口（与 safeentry.SafeEntry 同形态的包级单例）。
type Service struct{}

// Svc 访问白名单服务单例。
var Svc = &Service{}

// Get 返回当前配置（未加载时尝试从 KV 加载；数据库不可用时返回未启用）。
func (s *Service) Get() Config {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	return cache
}

// Enabled 是否已启用白名单。
func (s *Service) Enabled() bool {
	return s.Get().Enabled
}

// IsLoaded 是否已从 KV 加载过配置。
func (s *Service) IsLoaded() bool {
	mu.RLock()
	defer mu.RUnlock()
	return loaded
}

// Reload 从 KV 重新加载配置到内存缓存。
func (s *Service) Reload() {
	cfg, err := loadConfig()
	if err != nil {
		log.Warn("host_allowlist 加载失败（数据库可能尚未连接）", zap.Error(err))
		return
	}
	mu.Lock()
	cache = cfg
	loaded = true
	mu.Unlock()
}

// ResetCacheForTest 清空内存缓存（仅测试隔离用）。
func ResetCacheForTest() {
	mu.Lock()
	cache = Config{}
	loaded = false
	lastTry = time.Time{}
	mu.Unlock()
}

// Save 保存配置（enabled + hosts），规范化并去重后落库并刷新缓存。
func (s *Service) Save(enabled bool, hosts []string) (Config, error) {
	norm, err := normalizeEntries(hosts)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Enabled:   enabled,
		Hosts:     norm,
		UpdatedAt: time.Now().Unix(),
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return Config{}, err
	}
	if err = kvrepo.New().SetValue(kvType, kvKey, string(raw), `json`); err != nil {
		return Config{}, err
	}
	mu.Lock()
	cache = cfg
	loaded = true
	mu.Unlock()
	return cfg, nil
}

// Allowed 判断请求 Host 是否可访问（回环地址恒放行，白名单命中放行，
// 未启用或从未加载成功时放行）。
func (s *Service) Allowed(host string) bool {
	return allowed(host, s.Get())
}

// IsExemptPath 判断路径是否豁免白名单。
func (s *Service) IsExemptPath(path string) bool {
	for _, p := range ExemptPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// ---- 内部实现 ----

// loadConfig 从 KV 读取配置；无记录或解析失败时返回默认（未启用）配置。
func loadConfig() (Config, error) {
	raw, ok, err := kvrepo.New().GetValue(kvType, kvKey)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{}
	if ok && len(raw) > 0 {
		if jerr := json.Unmarshal([]byte(raw), &cfg); jerr != nil {
			return Config{}, jerr
		}
	}
	return cfg, nil
}

// normalizeEntries 规范化白名单条目：去空格/协议/路径/端口/尾点、转小写，
// 去重并丢弃非法条目；全部非法时返回错误。
func normalizeEntries(hosts []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := []string{}
	for _, h := range hosts {
		if n, ok := NormalizeHost(h); ok {
			if _, dup := seen[n]; dup {
				continue
			}
			seen[n] = struct{}{}
			out = append(out, n)
		}
	}
	if len(out) == 0 && len(hosts) > 0 {
		return nil, ErrNoValidHost
	}
	return out, nil
}

// NormalizeHost 规范化一个访问 URL / 主机条目：
//   - 去掉 http(s):// 协议前缀、路径与端口（含 IPv6 的 [::1]:port 形态）
//   - 去掉末尾点（FQDN 形态 gopanel.xx.com. → gopanel.xx.com）
//   - 转小写；保留开头的 *. 通配前缀（*.xx.com）
//
// 第二返回值 false 表示规范化后为空（非法条目）。
func NormalizeHost(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if strings.Compare(s, ``) == 0 {
		return ``, false
	}
	// 去协议前缀
	if i := strings.Index(s, `://`); i >= 0 {
		s = s[i+3:]
	}
	// 去路径（取第一个 / 之前）
	if i := strings.Index(s, `/`); i >= 0 {
		s = s[:i]
	}
	// 去端口：IPv6 字面量 [::1]:port 取括号内内容（去括号）；裸 IPv6（含多个
	// 冒号）整体保留；仅单个冒号视为 host:port（域名或 IPv4），取冒号前
	if strings.HasPrefix(s, `[`) {
		if i := strings.Index(s, `]`); i >= 0 {
			s = s[1:i]
		}
	} else if strings.Count(s, `:`) == 1 {
		if i := strings.Index(s, `:`); i >= 0 {
			s = s[:i]
		}
	}
	s = strings.TrimSpace(s)
	// 去尾点（FQDN 末尾点）
	s = strings.TrimSuffix(s, `.`)
	// 通配前缀仅允许整体 *. 开头（*.xx.com），其余位置不允许 *
	if strings.HasPrefix(s, `*.`) {
		s = `*.` + strings.ToLower(strings.TrimPrefix(s, `*.`))
	} else if strings.Contains(s, `*`) {
		return ``, false
	} else {
		s = strings.ToLower(s)
	}
	if strings.Compare(s, ``) == 0 {
		return ``, false
	}
	return s, true
}

// isLoopbackHost 判断规范化后的主机是否为回环地址（127.0.0.0/8、::1、localhost）。
func isLoopbackHost(host string) bool {
	if strings.Compare(host, `localhost`) == 0 {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

// allowed 核心判定：回环恒放行；未启用放行；命中白名单放行。
func allowed(host string, cfg Config) bool {
	norm, ok := NormalizeHost(host)
	if !ok {
		return false
	}
	if isLoopbackHost(norm) {
		return true
	}
	if !cfg.Enabled {
		return true
	}
	for _, e := range cfg.Hosts {
		if matchHost(norm, e) {
			return true
		}
	}
	return false
}

// matchHost 单条目匹配：*. 前缀条目匹配其下任意子域（不含根域自身），
// 普通条目精确匹配。
func matchHost(host, entry string) bool {
	if strings.HasPrefix(entry, `*.`) {
		suffix := entry[1:] // ".xx.com"
		return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
	}
	return strings.Compare(host, entry) == 0
}
