// Package apikey 面板 API Key 管理（系统设置域）。
//
// 系统设置中开启 API Key 功能后，外部程序可用 `X-API-Key` 头调用面板
// 已登录接口；每个 Key 强制绑定 IP 白名单（IP 或 CIDR 列表）：
//   - 白名单必填，禁止为空，也禁止配置「任意地址」（0.0.0.0/0、::/0 等）；
//   - 请求来源 IP 必须命中 Key 的白名单，否则按未认证处理；
//   - 总开关关闭时全部 Key 失效（不影响正常的会话 / Bearer 登录）。
//
// 存储复用 KV 表（与 IP 白名单同一模式）：开关与 Key 列表各占一个条目，
// 内存缓存一份快照，写入时读改写并即时刷新。
package apikey

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// KV 存储常量（与 IP 白名单共用 system 类型）
const (
	kvType       = `system`
	kvKeysKey    = `system.api_keys`       // Key 列表（JSON 数组）
	kvEnabledKey = `system.apikey_enabled` // 总开关（"1"/"0"）
	// KeyPrefix API Key 前缀（与登录 Bearer 令牌直观区分）
	KeyPrefix = `gpk_`
	// HeaderName API Key 请求头名称
	HeaderName = `X-API-Key`
	// maxWhitelist 单 Key 白名单条目上限（防误配超大列表）
	maxWhitelist = 100
)

// Key 单个 API Key 定义。
type Key struct {
	ID          string       `json:"id"`          // 唯一标识（随机生成，非自增）
	Name        string       `json:"name"`        // 展示名（如「家庭宽带 DDNS 脚本」）
	Key         string       `json:"key"`         // 完整密钥（gpk_ 前缀）
	Whitelist   []string     `json:"whitelist"`   // IP 白名单（IP 或 CIDR 列表，必填）
	Permissions []Permission `json:"permissions"` // 业务资源与读写权限（空 = 未配置，拒绝调用）
	Enabled     bool         `json:"enabled"`     // 是否启用
	Remark      string       `json:"remark"`      // 备注
	CreatedAt   int64        `json:"created_at"`  // 创建时间（Unix 秒）
	CreatedBy   string       `json:"created_by"`  // 创建人（用户 ID）
}

// state 缓存快照：总开关 + Key 列表。
type state struct {
	Enabled bool
	Keys    []Key
}

var (
	// mu 保护 cache 的读写
	mu sync.RWMutex
	// cache 内存快照（nil 表示尚未加载）
	cache *state
	// cacheAt 快照加载时间；非零时超过 cacheTTL 自动回读数据库。
	// 命令行（GoPanel-apikey）直接写库，运行中的服务没有进程内通知，
	// 靠短 TTL 让新 Key 在几秒内生效，而不是要求重启面板。
	cacheAt time.Time
)

// cacheTTL 跨进程变更的收敛窗口（鉴权热路径每 TTL 最多一次 KV 读取）。
const cacheTTL = 3 * time.Second

// loadState 从 KV 读取开关与 Key 列表。
func loadState() (*state, error) {
	enabledRaw, _, err := kvrepo.New().GetValue(kvType, kvEnabledKey)
	if err != nil {
		return nil, err
	}
	keysRaw, ok, err := kvrepo.New().GetValue(kvType, kvKeysKey)
	if err != nil {
		return nil, err
	}
	st := &state{Enabled: strings.Compare(enabledRaw, `1`) == 0, Keys: []Key{}}
	if ok && len(keysRaw) > 0 {
		if jerr := json.Unmarshal([]byte(keysRaw), &st.Keys); jerr != nil {
			return nil, jerr
		}
	}
	if st.Keys == nil {
		st.Keys = []Key{}
	}
	return st, nil
}

// snapshot 读取缓存快照（未加载时即时加载一次）。
//
// 返回的是**只读视图**：cache 与每个 Key 的 Whitelist 切片都可能在写入侧
// （Update / Delete 重新装配快照）被替换或复用，调用方在锁外遍历快照时
// 若与写入并发，会读到正在被修改的切片。这里统一复制出独立副本——调用点
// 都在鉴权热路径上，比较几个字符串的成本远低于一次数据竞争的排查成本。
func snapshot() *state {
	mu.RLock()
	st, at := cache, cacheAt
	mu.RUnlock()
	// at 为零表示测试直接注入的快照：视为常驻，不做 TTL 回读。
	if st == nil || (!at.IsZero() && time.Since(at) > cacheTTL) {
		loaded, err := loadState()
		if err != nil {
			// 读取失败按「无可用 Key」处理（鉴权失败关闭），但不覆盖旧快照：
			// 数据库瞬时抖动不应把已有 Key 一并写死为空。
			logger.Warn(`读取 API Key 配置失败`, zap.Error(err))
			return (&state{Keys: []Key{}}).clone()
		}
		mu.Lock()
		// 双检：并发请求只让第一个完成回读
		if cache == nil || (!cacheAt.IsZero() && time.Since(cacheAt) > cacheTTL) {
			cache, cacheAt = loaded, time.Now()
		}
		st = cache
		mu.Unlock()
	}
	return st.clone()
}

// clone 复制一份快照（含每个 Key 的白名单切片），供鉴权路径在锁外安全遍历。
func (s *state) clone() *state {
	if s == nil {
		return &state{Keys: []Key{}}
	}
	out := &state{Enabled: s.Enabled, Keys: make([]Key, len(s.Keys))}
	for i, k := range s.Keys {
		k.Whitelist = append([]string(nil), k.Whitelist...)
		k.Permissions = clonePermissions(k.Permissions)
		out.Keys[i] = k
	}
	return out
}

// saveState 持久化快照（调用方需持锁构造完整快照）。
func saveState(st *state) error {
	raw, err := json.Marshal(st.Keys)
	if err != nil {
		return err
	}
	value := `0`
	if st.Enabled {
		value = `1`
	}
	if err := kvrepo.New().SetValue(kvType, kvEnabledKey, value, `number`); err != nil {
		return err
	}
	return kvrepo.New().SetValue(kvType, kvKeysKey, string(raw), `json`)
}

// Enabled 返回 API Key 功能总开关。
func Enabled() bool {
	return snapshot().Enabled
}

// SetEnabled 设置总开关；关闭后全部 Key 立即失效。
func SetEnabled(on bool) error {
	mu.Lock()
	defer mu.Unlock()
	st, err := loadState()
	if err != nil {
		return err
	}
	st.Enabled = on
	if err := saveState(st); err != nil {
		return err
	}
	cache, cacheAt = st, time.Now()
	return nil
}

// List 返回全部 Key（含密钥明文，仅系统设置页展示）。
func List() []Key {
	return snapshot().Keys
}

// Create 新建 API Key：白名单必填且不允许「任意地址」，业务权限至少一项。
func Create(in CreateInput) (*Key, error) {
	name := strings.TrimSpace(in.Name)
	if strings.Compare(name, ``) == 0 {
		return nil, fmt.Errorf(`Key 名称不能为空`)
	}
	if err := ValidateWhitelist(in.Whitelist); err != nil {
		return nil, err
	}
	permissions, err := ValidatePermissions(in.Permissions)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	st, err := loadState()
	if err != nil {
		return nil, err
	}
	key := &Key{
		ID:          randomHex(8),
		Name:        name,
		Key:         KeyPrefix + randomHex(32),
		Whitelist:   normalizeWhitelist(in.Whitelist),
		Permissions: permissions,
		Enabled:     true,
		Remark:      strings.TrimSpace(in.Remark),
		CreatedAt:   time.Now().Unix(),
		CreatedBy:   in.CreatedBy,
	}
	st.Keys = append(st.Keys, *key)
	if err := saveState(st); err != nil {
		return nil, err
	}
	cache, cacheAt = st, time.Now()
	return key, nil
}

// UpdateInput 更新 Key 的可选字段（白名单 / 权限 nil 表示不修改）。
type UpdateInput struct {
	Name        string       // 展示名（空串表示沿用原值）
	Remark      string       // 备注
	Whitelist   []string     // IP 白名单（nil = 不修改）
	Enabled     *bool        // 启用状态（nil = 不修改）
	Permissions []Permission // 业务权限（nil = 不修改）
}

// Update 更新 Key：密钥不变，可改名称 / 备注 / 白名单 / 启用状态。
func Update(id string, in UpdateInput) (*Key, error) {
	mu.Lock()
	defer mu.Unlock()
	st, err := loadState()
	if err != nil {
		return nil, err
	}
	for i := range st.Keys {
		if strings.Compare(st.Keys[i].ID, id) != 0 {
			continue
		}
		if strings.Compare(strings.TrimSpace(in.Name), ``) != 0 {
			st.Keys[i].Name = strings.TrimSpace(in.Name)
		}
		st.Keys[i].Remark = strings.TrimSpace(in.Remark)
		if in.Whitelist != nil {
			if err := ValidateWhitelist(in.Whitelist); err != nil {
				return nil, err
			}
			st.Keys[i].Whitelist = normalizeWhitelist(in.Whitelist)
		}
		if in.Permissions != nil {
			permissions, perr := ValidatePermissions(in.Permissions)
			if perr != nil {
				return nil, perr
			}
			st.Keys[i].Permissions = permissions
		}
		if in.Enabled != nil {
			st.Keys[i].Enabled = *in.Enabled
		}
		if err := saveState(st); err != nil {
			return nil, err
		}
		cache, cacheAt = st, time.Now()
		out := st.Keys[i]
		return &out, nil
	}
	return nil, fmt.Errorf(`API Key 不存在`)
}

// Delete 删除指定 Key。
func Delete(id string) error {
	mu.Lock()
	defer mu.Unlock()
	st, err := loadState()
	if err != nil {
		return err
	}
	kept := make([]Key, 0, len(st.Keys))
	found := false
	for _, k := range st.Keys {
		if strings.Compare(k.ID, id) == 0 {
			found = true
			continue
		}
		kept = append(kept, k)
	}
	if !found {
		return fmt.Errorf(`API Key 不存在`)
	}
	st.Keys = kept
	if err := saveState(st); err != nil {
		return err
	}
	cache, cacheAt = st, time.Now()
	return nil
}
