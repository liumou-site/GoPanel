// safe_entry_store.go 安全入口的持久化与内存缓存。
//
// 存储位置为框架自带的 gopanel_kv 数据表（与 IP 白名单同一机制）；
// 内存缓存用于避免中间件每次请求都查库。
package safeentry

import (
	"encoding/json"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// safeEntryCacheTTL 内存缓存有效期：命令行（-sd / -sr）是**另一个进程**直接写库，
// 运行中的面板看不到这次写入，只能定期回读 KV 才能让变更生效。
// 缩短到秒级即可做到「命令行改完 ≈ 实时生效」，无需重启服务；
// 变量而非常量，便于单测把 TTL 设为 0 验证回读路径。
var safeEntryCacheTTL = time.Second

// safeEntryData 安全入口持久化数据
type safeEntryData struct {
	Enabled   bool   `json:"enabled"`   // 是否启用安全入口
	Path      string `json:"path"`      // 随机登录路径（仅路径片段，如 x7k2m9qd）
	UpdatedAt int64  `json:"updatedAt"` // 最近一次生成/变更时间（Unix 秒）
}

const (
	safeEntryKVKey  = `system.safe_entry`
	safeEntryKVType = `system`
)

var (
	safeEntryMu      sync.RWMutex
	safeEntryCache   *safeEntryData
	safeEntryLoaded  bool
	safeEntryCacheAt time.Time // 缓存写入/回读时间，用于 TTL 判定
)

// loadSafeEntryData 从 KV 读取安全入口配置；数据库未就绪时返回错误
// （全局中间件在安装向导阶段会被调用，必须允许数据库尚未连接）。
// 第二返回值 exists 表示 KV 中是否真有记录：用于区分「从未配置过」
// （应按默认开启自动初始化）与「用户主动关闭过」（应保持关闭）。
func loadSafeEntryData() (data *safeEntryData, exists bool, err error) {
	raw, ok, err := kvrepo.New().GetValue(safeEntryKVType, safeEntryKVKey)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return &safeEntryData{}, false, nil
	}
	data = &safeEntryData{}
	if len(raw) > 0 {
		if jerr := json.Unmarshal([]byte(raw), data); jerr != nil {
			return nil, true, jerr
		}
	}
	return data, true, nil
}

// saveSafeEntryData 写入 KV 并刷新内存缓存
func saveSafeEntryData(data *safeEntryData) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(safeEntryKVType, safeEntryKVKey, string(raw), `json`); err != nil {
		return err
	}
	setSafeEntryCache(data)
	return nil
}

// DBReady 数据库连接是否可用（供启动日志与接口层判断配置是否就绪）。
// 未连接时返回错误描述，便于直接打印到日志。
func DBReady() error {
	return kvrepo.New().Ready()
}

// setSafeEntryCache 写入内存缓存
func setSafeEntryCache(data *safeEntryData) {
	safeEntryMu.Lock()
	safeEntryCache = data
	safeEntryLoaded = true
	safeEntryCacheAt = time.Now()
	safeEntryMu.Unlock()
}

// resetSafeEntryCache 清空内存缓存（配置写入异常或测试隔离时使用）
func resetSafeEntryCache() {
	safeEntryMu.Lock()
	safeEntryCache = nil
	safeEntryLoaded = false
	safeEntryCacheAt = time.Time{}
	safeEntryMu.Unlock()
}

// ResetSafeEntryCacheForTest 清空安全入口内存缓存（仅测试与诊断使用）。
//
// 生产代码不调用：缓存生命周期由 currentSafeEntry / setSafeEntryCache 管理；
// 此函数用于跨包测试中隔离用例之间的缓存状态。
func ResetSafeEntryCacheForTest() { resetSafeEntryCache() }

// getSafeEntryCache 读取内存缓存及其写入时间（第二返回值表示缓存是否已加载）
func getSafeEntryCache() (*safeEntryData, bool, time.Time) {
	safeEntryMu.RLock()
	defer safeEntryMu.RUnlock()
	return safeEntryCache, safeEntryLoaded, safeEntryCacheAt
}

// cacheFresh 缓存是否仍在有效期内（调用方需已持有缓存快照）。
func cacheFresh(at time.Time) bool {
	return time.Since(at) < safeEntryCacheTTL
}

// currentSafeEntryLocked 返回当前配置；要求调用方已持有 safeEntryOnce。
// 内部只做缓存 double-check 与 KV 加载/初始化，避免与 setPath / SetEnabled
// 外层锁重复加锁导致自死锁。
//
// 缓存超过 TTL 后回读一次 KV：命令行（-sd / -sr）由另一个进程直接写库，
// 不重新读取的话运行中的面板会一直用启动时的旧值，直到重启才生效。
func currentSafeEntryLocked() *safeEntryData {
	// double-check：并发首个请求时，持锁后另一个请求可能已完成初始化
	cached, loaded, at := getSafeEntryCache()
	if loaded && cached != nil && cacheFresh(at) {
		return cached
	}
	data, exists, err := loadSafeEntryData()
	if err != nil {
		// 读库失败时沿用旧缓存：一次数据库抖动不能把安全入口变成「放行」，
		// 也不能让 -sd 之外的管理操作回退成默认开启。
		if loaded && cached != nil {
			return cached
		}
		return &safeEntryData{}
	}
	if !exists {
		// 首次使用：默认开启安全入口并生成随机路径
		data = &safeEntryData{
			Enabled:   true,
			Path:      GenerateSafeEntryPath(),
			UpdatedAt: nowUnixSec(),
		}
		// 落库失败时退化为空配置（不拦截），避免把用户锁在系统外；
		// 下一次请求会再次尝试初始化
		if saveErr := saveSafeEntryData(data); saveErr != nil {
			return &safeEntryData{}
		}
		return data
	}
	setSafeEntryCache(data)
	return data
}

// currentSafeEntry 返回当前配置；未加载时尝试从 KV 加载。
// 数据库不可用（安装向导阶段）时返回空配置，即不拦截任何请求。
//
// 首次使用（KV 中无任何记录）时自动初始化为「默认开启 + 随机路径」并落库：
// 这样安全入口开箱即启用，且路径稳定可被 -se 取回；用户在后台手动关闭后，
// KV 中已存在 Enabled=false 的记录，后续不会再被自动开启覆盖。
func currentSafeEntry() *safeEntryData {
	if data, loaded, at := getSafeEntryCache(); loaded && data != nil && cacheFresh(at) {
		return data
	}
	safeEntryOnce.Lock()
	defer safeEntryOnce.Unlock()
	return currentSafeEntryLocked()
}
