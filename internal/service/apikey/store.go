// store.go API Key 持久化、缓存快照与密钥摘要处理（自 apikey.go 拆分，保持文件行数可控）。
package apikey

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"

	"go.uber.org/zap"
)

// persistedKey 是落库 JSON 结构：持久化摘要与脱敏信息，绝不写入明文 Key。
type persistedKey struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Key         string       `json:"key,omitempty"` // 仅兼容旧库明文迁移读取，新数据不写
	KeyHash     string       `json:"key_hash,omitempty"`
	KeyMask     string       `json:"key_mask,omitempty"`
	Whitelist   []string     `json:"whitelist"`
	Permissions []Permission `json:"permissions"`
	Enabled     bool         `json:"enabled"`
	Remark      string       `json:"remark"`
	CreatedAt   int64        `json:"created_at"`
	CreatedBy   string       `json:"created_by"`
	ExpiresAt   int64        `json:"expires_at,omitempty"`
	RotatedAt   int64        `json:"rotated_at,omitempty"`
}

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
		var rows []persistedKey
		if jerr := json.Unmarshal([]byte(keysRaw), &rows); jerr != nil {
			return nil, jerr
		}
		for _, row := range rows {
			st.Keys = append(st.Keys, Key{
				ID: row.ID, Name: row.Name, Key: row.Key, KeyHash: row.KeyHash, KeyMask: row.KeyMask,
				Whitelist: row.Whitelist, Permissions: row.Permissions, Enabled: row.Enabled,
				Remark: row.Remark, CreatedAt: row.CreatedAt, CreatedBy: row.CreatedBy,
				ExpiresAt: row.ExpiresAt, RotatedAt: row.RotatedAt,
			})
		}
	}
	if st.Keys == nil {
		st.Keys = []Key{}
	}
	if normalizeLoadedKeys(st) {
		_ = saveState(st)
	}
	return st, nil
}

// currentSnapshot 返回当前只读快照引用（状态发布后不可变，写操作整体替换指针）。
func currentSnapshot() *state {
	mu.RLock()
	st, at := cache, cacheAt
	mu.RUnlock()
	if st != nil && (at.IsZero() || time.Since(at) <= cacheTTL) {
		return st
	}
	loadMu.Lock()
	defer loadMu.Unlock()
	mu.RLock()
	st, at = cache, cacheAt
	mu.RUnlock()
	if st != nil && (at.IsZero() || time.Since(at) <= cacheTTL) {
		return st
	}
	loaded, err := loadState()
	if err != nil {
		logger.Warn(`读取 API Key 配置失败`, zap.Error(err))
		return &state{Keys: []Key{}}
	}
	mu.Lock()
	cache, cacheAt = loaded, time.Now()
	mu.Unlock()
	return loaded
}

// hashKey 计算 API Key 的 SHA-256 十六进制摘要。
func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// maskKey 生成密钥脱敏展示。
func maskKey(key string) string {
	if len(key) <= 8 {
		return `gpk_****`
	}
	return key[:4] + `****` + key[len(key)-4:]
}

// normalizeLoadedKeys 将旧数据中可能残留的明文 Key 迁移为摘要（含脱敏展示）。
func normalizeLoadedKeys(st *state) bool {
	changed := false
	for i := range st.Keys {
		k := &st.Keys[i]
		if strings.Compare(k.KeyHash, ``) == 0 && strings.Compare(k.Key, ``) != 0 {
			k.KeyMask = maskKey(k.Key)
			k.KeyHash = hashKey(k.Key)
			k.Key = ``
			changed = true
		}
		if strings.Compare(k.KeyMask, ``) == 0 && strings.Compare(k.KeyHash, ``) != 0 {
			// 无明文无法还原完整 Key，仅显示已隐藏
			k.KeyMask = `gpk_****`
			changed = true
		}
	}
	return changed
}

// saveState 持久化快照（调用方需持锁构造完整快照）。
func saveState(st *state) error {
	rows := make([]persistedKey, 0, len(st.Keys))
	for _, k := range st.Keys {
		rows = append(rows, persistedKey{
			ID: k.ID, Name: k.Name, KeyHash: k.KeyHash, KeyMask: k.KeyMask,
			Whitelist: k.Whitelist, Permissions: k.Permissions, Enabled: k.Enabled,
			Remark: k.Remark, CreatedAt: k.CreatedAt, CreatedBy: k.CreatedBy,
			ExpiresAt: k.ExpiresAt, RotatedAt: k.RotatedAt,
		})
	}
	raw, err := json.Marshal(rows)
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
