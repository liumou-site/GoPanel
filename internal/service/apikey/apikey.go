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
	"fmt"
	"strings"
	"sync"
	"time"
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
	ID          string       `json:"id"`                   // 唯一标识（随机生成，非自增）
	Name        string       `json:"name"`                 // 展示名（如「家庭宽带 DDNS 脚本」）
	Key         string       `json:"key,omitempty"`        // 完整密钥（仅创建/轮换响应返回一次，列表为空）
	KeyHash     string       `json:"-"`                    // 密钥 SHA-256 摘要（持久化只存摘要）
	KeyMask     string       `json:"key_mask,omitempty"`   // 密钥脱敏展示（gpk_****abcd）
	Whitelist   []string     `json:"whitelist"`            // IP 白名单（IP 或 CIDR 列表，必填）
	Permissions []Permission `json:"permissions"`          // 业务资源与读写权限（空 = 未配置，拒绝调用）
	Enabled     bool         `json:"enabled"`              // 是否启用
	Remark      string       `json:"remark"`               // 备注
	CreatedAt   int64        `json:"created_at"`           // 创建时间（Unix 秒）
	CreatedBy   string       `json:"created_by"`           // 创建人（用户 ID）
	ExpiresAt   int64        `json:"expires_at,omitempty"` // 过期时间（Unix 秒，0 表示不过期）
	RotatedAt   int64        `json:"rotated_at,omitempty"` // 最近轮换时间（Unix 秒）
}

// state 缓存快照：总开关 + Key 列表。
type state struct {
	Enabled bool
	Keys    []Key
}

var (
	// mu 保护 cache 的读写
	mu sync.RWMutex
	// loadMu 串行化快照回读，避免缓存过期时并发请求同时查询数据库
	loadMu sync.Mutex
	// cache 内存快照（nil 表示尚未加载）
	cache *state
	// cacheAt 快照加载时间；非零时超过 cacheTTL 自动回读数据库。
	// 命令行（GoPanel-apikey）直接写库，运行中的服务没有进程内通知，
	// 靠短 TTL 让新 Key 在几秒内生效，而不是要求重启面板。
	cacheAt time.Time
)

// cacheTTL 跨进程变更的收敛窗口（鉴权热路径每 TTL 最多一次 KV 读取）。
const cacheTTL = 3 * time.Second

// Enabled 返回 API Key 功能总开关。
func Enabled() bool {
	return currentSnapshot().Enabled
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

// List 返回全部 Key 的脱敏视图（不返回明文密钥）。
func List() []Key {
	st := currentSnapshot()
	out := make([]Key, len(st.Keys))
	for i, k := range st.Keys {
		k.Whitelist = append([]string(nil), k.Whitelist...)
		k.Permissions = clonePermissions(k.Permissions)
		k.Key = ``
		out[i] = k
	}
	return out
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
	if in.ExpiresAt > 0 && in.ExpiresAt <= time.Now().Unix() {
		return nil, fmt.Errorf(`过期时间必须晚于当前时间`)
	}
	plain := KeyPrefix + randomHex(32)
	stored := Key{
		ID:          randomHex(8),
		Name:        name,
		KeyHash:     hashKey(plain),
		KeyMask:     maskKey(plain),
		Whitelist:   normalizeWhitelist(in.Whitelist),
		Permissions: permissions,
		Enabled:     true,
		Remark:      strings.TrimSpace(in.Remark),
		CreatedAt:   time.Now().Unix(),
		CreatedBy:   in.CreatedBy,
		ExpiresAt:   in.ExpiresAt,
	}
	st.Keys = append(st.Keys, stored)
	if err := saveState(st); err != nil {
		return nil, err
	}
	cache, cacheAt = st, time.Now()
	resp := stored
	resp.Key = plain
	resp.Whitelist = append([]string(nil), stored.Whitelist...)
	resp.Permissions = clonePermissions(stored.Permissions)
	return &resp, nil
}

// UpdateInput 更新 Key 的可选字段（白名单 / 权限 nil 表示不修改）。
type UpdateInput struct {
	Name        string       // 展示名（空串表示沿用原值）
	Remark      string       // 备注
	Whitelist   []string     // IP 白名单（nil = 不修改）
	Enabled     *bool        // 启用状态（nil = 不修改）
	Permissions []Permission // 业务权限（nil = 不修改）
	ExpiresAt   *int64       // 过期时间（nil = 不修改，0 = 改为不过期）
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
		if in.ExpiresAt != nil {
			if *in.ExpiresAt > 0 && *in.ExpiresAt <= time.Now().Unix() {
				return nil, fmt.Errorf(`过期时间必须晚于当前时间`)
			}
			st.Keys[i].ExpiresAt = *in.ExpiresAt
		}
		if err := saveState(st); err != nil {
			return nil, err
		}
		cache, cacheAt = st, time.Now()
		out := st.Keys[i]
		out.Key = ``
		out.Whitelist = append([]string(nil), out.Whitelist...)
		out.Permissions = clonePermissions(out.Permissions)
		return &out, nil
	}
	return nil, fmt.Errorf(`API Key 不存在`)
}

// Rotate 轮换指定 Key 的密钥：生成新密钥、写入新摘要，旧密钥立即失效。
func Rotate(id string) (*Key, error) {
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
		plain := KeyPrefix + randomHex(32)
		st.Keys[i].KeyHash = hashKey(plain)
		st.Keys[i].KeyMask = maskKey(plain)
		st.Keys[i].Key = ``
		st.Keys[i].RotatedAt = time.Now().Unix()
		if err := saveState(st); err != nil {
			return nil, err
		}
		cache, cacheAt = st, time.Now()
		out := st.Keys[i]
		out.Key = plain
		out.Whitelist = append([]string(nil), out.Whitelist...)
		out.Permissions = clonePermissions(out.Permissions)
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
