// login_lock.go 客户端 IP 登录失败锁定。
//
// 背景：管理后台登录接口暴露在公网时容易被脚本持续爆破。IP 白名单与安全入口
// 只解决「看不到 / 找不到」的问题，一旦入口泄漏仍可无限次尝试密码，
// 因此这里补充「同一 IP 连续登录失败达阈值即锁定一段时间」的能力：
//
//   - 默认连续失败 3 次锁定 5 分钟（阈值与时长可由环境变量 / 配置文件 / 命令行覆盖）
//   - 锁定期内的登录请求由中间件（backend/middleware/login_lock.go）直接拦截，
//     不再进入认证逻辑，避免继续消耗密码校验的开销
//   - 数据仅存于进程内存，重启即失效（不落库、不写文件）
//   - 登录成功后清零该 IP 的失败计数（在 /login 处理器中显式调用 Reset）
//   - 黑名单 IP 可通过终端解锁：`./GoPanel -ul` 查看、`./GoPanel -ul <IP>` 解锁
//
// 设计约束：
//   - 存储必须支持并发访问（中间件在多个 goroutine 中读写），统一用互斥锁保护；
//   - 条目需惰性淘汰（LockedUntil 过期的黑名单、长期无失败记录的计数），
//     避免被大量伪造源 IP 撑爆内存；
//   - 不依赖数据库与 echo.Context，便于终端解锁与单元测试直接复用。
package loginlock

import (
	"net"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 锁定策略默认值
const (
	defaultLoginMaxFailures = 3               // 连续失败次数阈值
	defaultLoginLockTTL     = 5 * time.Minute // 锁定时长
	defaultLoginFailWindow  = 10 * time.Minute
	// 失败计数窗口：超过该时长未再失败的计数会被清零，
	// 避免「一天里零散失败 3 次」也被判定为爆破。
)

// loginLockMaxEntries 内存条目硬上限：超过后主动淘汰过期/未锁定的旧记录，
// 防止伪造源 IP 把失败计数表撑爆。
const loginLockMaxEntries = 10000

// LoginLockState 单个 IP 的登录失败状态
type LoginLockState struct {
	IP          string    `json:"ip"`          // 客户端 IP
	Failures    int       `json:"failures"`    // 连续失败次数
	LockedUntil time.Time `json:"lockedUntil"` // 锁定截止时间（零值表示未锁定）
	LastFailure time.Time `json:"lastFailure"` // 最近一次失败时间
}

// Locked 当前是否处于锁定期
func (s LoginLockState) Locked() bool {
	return s.LockedAt(time.Now())
}

// LockedAt 在指定时间点是否处于锁定期（Locked 的可注入时间版本）
func (s LoginLockState) LockedAt(now time.Time) bool {
	return !s.LockedUntil.IsZero() && now.Before(s.LockedUntil)
}

// Remaining 锁定剩余时长（未锁定时为 0）
func (s LoginLockState) Remaining() time.Duration {
	return s.RemainingAt(time.Now())
}

// RemainingAt 在指定时间点计算的剩余锁定时长
func (s LoginLockState) RemainingAt(now time.Time) time.Duration {
	if !s.LockedAt(now) {
		return 0
	}
	return s.LockedUntil.Sub(now)
}

// LoginLockConfig 锁定策略配置
type LoginLockConfig struct {
	Enabled     bool          // 是否启用登录失败锁定
	MaxFailures int           // 连续失败次数阈值
	LockTTL     time.Duration // 锁定时长
	FailWindow  time.Duration // 失败计数窗口
}

// LoginLockService 登录失败锁定服务（内存实现，重启失效）
type LoginLockService struct {
	mu      sync.Mutex                 // 互斥锁，保护 entries 并发读写
	entries map[string]*LoginLockState // 归一化 IP -> 失败状态
	config  LoginLockConfig            // 当前锁定策略
	nowFunc func() time.Time           // 便于测试注入时间
}

// LoginLock 锁定服务单例，由 initLoginLockConfig 初始化配置
var LoginLock = newLoginLockService(LoginLockConfig{
	Enabled:     true,
	MaxFailures: defaultLoginMaxFailures,
	LockTTL:     defaultLoginLockTTL,
	FailWindow:  defaultLoginFailWindow,
})

func newLoginLockService(config LoginLockConfig) *LoginLockService {
	if config.MaxFailures <= 0 {
		config.MaxFailures = defaultLoginMaxFailures
	}
	if config.LockTTL <= 0 {
		config.LockTTL = defaultLoginLockTTL
	}
	if config.FailWindow <= 0 {
		config.FailWindow = defaultLoginFailWindow
	}
	return &LoginLockService{
		entries: make(map[string]*LoginLockState),
		config:  config,
		nowFunc: time.Now,
	}
}

// IsEnabled 是否启用登录失败锁定（加锁读配置，避免与 SetConfig 数据竞争）。
func (s *LoginLockService) IsEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config.Enabled
}

// Config 返回当前策略配置（加锁读）。
func (s *LoginLockService) Config() LoginLockConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// SetConfig 更新策略配置（终端启动参数在服务启动前调用，无需加锁）
func (s *LoginLockService) SetConfig(config LoginLockConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setConfigLocked(config)
}

func (s *LoginLockService) setConfigLocked(config LoginLockConfig) {
	if config.MaxFailures <= 0 {
		config.MaxFailures = defaultLoginMaxFailures
	}
	if config.LockTTL <= 0 {
		config.LockTTL = defaultLoginLockTTL
	}
	if config.FailWindow <= 0 {
		config.FailWindow = defaultLoginFailWindow
	}
	s.config = config
}

// normalizeIP 统一 IP 表示形式（IPv6 归一化、去空白与端口）；
// 返回空串表示无法识别，调用方应放弃计数（不能按 IP 维度限速）
func normalizeIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if strings.Compare(ip, ``) == 0 {
		return ``
	}
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return ``
	}
	if v4 := parsed.To4(); v4 != nil {
		return v4.String()
	}
	return parsed.String()
}

// State 查询指定 IP 当前状态（IP 未记录时返回零值）
func (s *LoginLockService) State(ip string) LoginLockState {
	key := normalizeIP(ip)
	if strings.Compare(key, ``) == 0 {
		return LoginLockState{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]
	if !ok {
		return LoginLockState{IP: key}
	}
	if s.evictExpiredLocked(entry) {
		delete(s.entries, key)
		return LoginLockState{IP: key}
	}
	return *entry
}

// IsLocked 指定 IP 是否处于锁定期
func (s *LoginLockService) IsLocked(ip string) bool {
	if !s.IsEnabled() {
		return false
	}
	return s.State(ip).Locked()
}

// Failure 记录一次登录失败。
// 返回记录后的状态；达到阈值时状态中的 LockedUntil 即为锁定截止时间。
func (s *LoginLockService) Failure(ip string) LoginLockState {
	key := normalizeIP(ip)
	if strings.Compare(key, ``) == 0 || !s.IsEnabled() {
		return LoginLockState{IP: key}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	entry, ok := s.entries[key]
	if !ok {
		entry = &LoginLockState{IP: key}
		s.entries[key] = entry
	}
	// 计数窗口过期或上一轮锁定已结束：重新开始计数
	if !entry.LockedUntil.IsZero() && !now.Before(entry.LockedUntil) {
		entry.LockedUntil = time.Time{}
		entry.Failures = 0
	}
	if entry.Failures > 0 && now.Sub(entry.LastFailure) > s.config.FailWindow {
		entry.Failures = 0
	}
	entry.Failures++
	entry.LastFailure = now
	if entry.Failures >= s.config.MaxFailures {
		entry.LockedUntil = now.Add(s.config.LockTTL)
		logger.Warn(`客户端 IP 因登录失败次数过多被锁定`,
			zap.String(`client_ip`, key),
			zap.Int(`failures`, entry.Failures),
			zap.String(`locked_until`, entry.LockedUntil.Format(time.RFC3339)),
		)
	}
	s.evictOverflowLocked(now, key)
	return *entry
}
