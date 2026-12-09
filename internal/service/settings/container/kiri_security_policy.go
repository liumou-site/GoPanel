// kiri_security_policy.go Kiri 镜像拉取安全策略的持久化与校验。
//
// Kiri 的 daemon.json 只有 registry-mirrors 与 insecure-registries 两个放宽
// 镜像拉取的字段，没有独立的「安全策略」开关。面板把策略保存在自己的 KV：
//   - strict：严格模式，拉取失败不自动放宽；
//   - compatible：兼容模式，Kiri 拒绝 HTTPS→HTTP 跳转时，面板把错误中明确
//     出现的跳转主机追加到 insecure-registries，再重试一次拉取。
//
// 策略只影响「面板自动追加」这一动作，不会清除用户手动维护的不安全仓库。
package container

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	// KiriSecurityPolicyStrict 严格模式：不自动放宽镜像拉取安全限制（默认）。
	KiriSecurityPolicyStrict = `strict`
	// KiriSecurityPolicyCompatible 兼容模式：自动放行镜像仓库返回的 HTTP 跳转主机。
	KiriSecurityPolicyCompatible = `compatible`

	kiriSecurityPolicyKVKey  = `container.kiri_security_policy`
	kiriSecurityPolicyKVType = `container`
)

var (
	kiriSecurityPolicyMu     sync.RWMutex
	kiriSecurityPolicyCache  string
	kiriSecurityPolicyLoaded bool
)

// KiriSecurityPolicyGet 读取当前策略；未配置或数据库不可用时回退 strict。
func KiriSecurityPolicyGet() string {
	kiriSecurityPolicyMu.RLock()
	cached, loaded := kiriSecurityPolicyCache, kiriSecurityPolicyLoaded
	kiriSecurityPolicyMu.RUnlock()
	if loaded {
		return cached
	}
	kiriSecurityPolicyMu.Lock()
	defer kiriSecurityPolicyMu.Unlock()
	if kiriSecurityPolicyLoaded {
		return kiriSecurityPolicyCache
	}
	kiriSecurityPolicyCache = loadKiriSecurityPolicy()
	kiriSecurityPolicyLoaded = true
	return kiriSecurityPolicyCache
}

// loadKiriSecurityPolicy 从 KV 读取策略；无记录 / 解析失败回退严格模式。
func loadKiriSecurityPolicy() string {
	raw, ok, err := kvrepo.New().GetValue(kiriSecurityPolicyKVType, kiriSecurityPolicyKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return KiriSecurityPolicyStrict
	}
	var stored struct {
		Policy string `json:"security_policy"`
	}
	if jerr := json.Unmarshal([]byte(raw), &stored); jerr != nil {
		return KiriSecurityPolicyStrict
	}
	policy, verr := ValidateKiriSecurityPolicy(stored.Policy)
	if verr != nil {
		return KiriSecurityPolicyStrict
	}
	return policy
}

// KiriSecurityPolicySave 保存策略并刷新内存缓存。
func KiriSecurityPolicySave(raw string) (string, error) {
	policy, err := ValidateKiriSecurityPolicy(raw)
	if err != nil {
		return KiriSecurityPolicyGet(), err
	}
	data, merr := json.Marshal(struct {
		Policy    string `json:"security_policy"`
		UpdatedAt int64  `json:"updated_at"`
	}{Policy: policy, UpdatedAt: time.Now().Unix()})
	if merr != nil {
		return KiriSecurityPolicyGet(), merr
	}
	if serr := kvrepo.New().SetValue(kiriSecurityPolicyKVType, kiriSecurityPolicyKVKey, string(data), `json`); serr != nil {
		return KiriSecurityPolicyGet(), serr
	}
	kiriSecurityPolicyMu.Lock()
	kiriSecurityPolicyCache = policy
	kiriSecurityPolicyLoaded = true
	kiriSecurityPolicyMu.Unlock()
	return policy, nil
}

// ValidateKiriSecurityPolicy 校验并归一化策略：留空按严格模式处理。
func ValidateKiriSecurityPolicy(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ``, KiriSecurityPolicyStrict:
		return KiriSecurityPolicyStrict, nil
	case KiriSecurityPolicyCompatible:
		return KiriSecurityPolicyCompatible, nil
	default:
		return ``, fmt.Errorf(`安全策略不合法（可选 %s / %s）: %s`,
			KiriSecurityPolicyStrict, KiriSecurityPolicyCompatible, strings.TrimSpace(raw))
	}
}

// KiriSecurityPolicyLabel 返回策略的中文名称，用于日志。
func KiriSecurityPolicyLabel(policy string) string {
	if strings.Compare(policy, KiriSecurityPolicyCompatible) == 0 {
		return `兼容`
	}
	return `严格`
}
