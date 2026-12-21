package bastion

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 安全码存储位置（沿用框架自带的 gopanel_kv 表，与安全入口/IP 白名单一致）
const (
	securityKVKey  = `system.ssh_bastion_security`
	securityKVType = `system`
	// 安全码长度约束
	securityCodeMinLen = 4
	securityCodeMaxLen = 64
)

// securityPersist 安全码落库结构
type securityPersist struct {
	Enabled   bool   `json:"enabled"`   // 是否开启安全码防护
	Salt      string `json:"salt"`      // 哈希盐（随机生成）
	Hash      string `json:"hash"`      // 安全码哈希值（不落明文）
	UpdatedAt int64  `json:"updatedAt"` // 最近更新时间戳（秒）
}

var (
	securityMu     sync.RWMutex
	securityCache  *securityPersist
	securityLoaded bool
)

// loadSecurity 从 KV 读取安全码配置（未配置时返回空配置，不视为错误）
func loadSecurity() (*securityPersist, error) {
	row, err := kvrepo.New().GetByKeyOptional(securityKVType, securityKVKey)
	if err != nil {
		return nil, err
	}
	data := &securityPersist{}
	if row == nil || len(row.Value) == 0 {
		return data, nil
	}
	if jerr := json.Unmarshal([]byte(row.Value), data); jerr != nil {
		return nil, jerr
	}
	return data, nil
}

// saveSecurity 写入 KV 并刷新缓存
func saveSecurity(data *securityPersist) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	repo := kvrepo.New()
	row, err := repo.GetByKeyOptional(securityKVType, securityKVKey)
	if err != nil {
		return err
	}
	if row != nil {
		row.Value = string(raw)
		err = repo.Update(row)
	} else {
		err = repo.Create(&kvdata.KV{
			Key:          securityKVKey,
			Type:         securityKVType,
			ChildKeyType: `json`,
			Value:        string(raw),
			Created:      util.ToUint(time.Now().Unix()),
		})
	}
	if err != nil {
		return err
	}
	securityMu.Lock()
	securityCache = data
	securityLoaded = true
	securityMu.Unlock()
	return nil
}

// currentSecurity 返回当前安全码配置（数据库不可用时视为未启用）
func currentSecurity() *securityPersist {
	securityMu.RLock()
	if data, loaded := securityCache, securityLoaded; loaded && data != nil {
		securityMu.RUnlock()
		return data
	}
	securityMu.RUnlock()
	data, err := loadSecurity()
	if err != nil {
		return &securityPersist{}
	}
	securityMu.Lock()
	securityCache = data
	securityLoaded = true
	securityMu.Unlock()
	return data
}

// ValidateSecurityCode 校验安全码格式
func ValidateSecurityCode(code string) error {
	code = strings.TrimSpace(code)
	if len(code) < securityCodeMinLen || len(code) > securityCodeMaxLen {
		return ErrInvalidInput
	}
	return nil
}

// SetSecurityCode 设置/重置安全码；reset 为 true 时可覆盖已有安全码而无需旧码
func (s *Service) SetSecurityCode(code string, enabled bool) (*SecurityView, error) {
	code = strings.TrimSpace(code)
	if cur := currentSecurity(); strings.Compare(cur.Hash, ``) != 0 {
		// 已存在安全码：必须携带当前安全码方可变更（由 handler 在调用前校验）
		if err := ValidateSecurityCode(code); err != nil {
			return nil, err
		}
	} else if err := ValidateSecurityCode(code); err != nil {
		return nil, err
	}
	salt, err := secret.GenerateSalt()
	if err != nil {
		return nil, err
	}
	hash, err := secret.HashSecurityCode(code, salt)
	if err != nil {
		return nil, err
	}
	data := &securityPersist{
		Enabled:   enabled,
		Salt:      salt,
		Hash:      hash,
		UpdatedAt: time.Now().Unix(),
	}
	if err := saveSecurity(data); err != nil {
		return nil, err
	}
	// 安全码变更后，已通过的会话标记全部失效，需重新校验
	clearAllGatePassed()
	return &SecurityView{Enabled: data.Enabled, UpdatedAt: data.UpdatedAt}, nil
}

// SetSecurityEnabled 开启/关闭安全码防护（关闭需携带正确安全码，由 handler 校验）
func (s *Service) SetSecurityEnabled(enabled bool) (*SecurityView, error) {
	cur := currentSecurity()
	if strings.Compare(cur.Hash, ``) == 0 {
		return nil, ErrSecurityCodeNotSet
	}
	data := &securityPersist{
		Enabled:   enabled,
		Salt:      cur.Salt,
		Hash:      cur.Hash,
		UpdatedAt: time.Now().Unix(),
	}
	if err := saveSecurity(data); err != nil {
		return nil, err
	}
	return &SecurityView{Enabled: data.Enabled, UpdatedAt: data.UpdatedAt}, nil
}

// SecurityEnabled 安全码防护是否开启
func SecurityEnabled() bool {
	cur := currentSecurity()
	return cur.Enabled && strings.Compare(cur.Hash, ``) != 0
}

// HasSecurityCode 是否已设置安全码
func HasSecurityCode() bool { return strings.Compare(currentSecurity().Hash, ``) != 0 }

// CheckSecurityCode 校验安全码是否正确
func CheckSecurityCode(code string) bool {
	cur := currentSecurity()
	return secret.VerifySecurityCode(strings.TrimSpace(code), cur.Salt, cur.Hash)
}

// setSecurityForTest 直接写入内存缓存（仅测试使用，避免依赖数据库）
func setSecurityForTest(data *securityPersist) { //nolint:unused // 仅供单元测试使用
	securityMu.Lock()
	securityCache = data
	securityLoaded = true
	securityMu.Unlock()
}

// ResetSecurityCache 清空内存缓存（供测试与配置变更后强制重载使用）
func ResetSecurityCache() {
	securityMu.Lock()
	securityCache = nil
	securityLoaded = false
	securityMu.Unlock()
	clearAllGatePassed()
}
