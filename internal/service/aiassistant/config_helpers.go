package aiassistant

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// resolveItem 解密单组配置，得到一次上游调用所需的明文参数。
func resolveItem(item *aidata.AiConfig) (*ResolvedConfig, error) {
	key, err := secret.Decrypt(item.APIKey, secret.ContextAIAssistantCredential)
	if err != nil {
		return nil, fmt.Errorf(`API Key 无法解密，请重新保存配置：%w`, err)
	}
	if key == `` {
		return nil, ErrKeyMissing
	}
	return &ResolvedConfig{
		Provider: item.Provider, BaseURL: item.BaseURL,
		Model: item.Model, APIKey: key,
	}, nil
}

func providerName(p aidata.Provider) string {
	for _, item := range Providers() {
		if item.ID == p {
			return item.Name
		}
	}
	return `AI 服务`
}

// maskKey 生成接口可回显的脱敏预览，绝不返回密钥明文。
func maskKey(plain string) string {
	value := strings.TrimSpace(plain)
	if value == `` {
		return ``
	}
	tail := value
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return `sk-****` + tail
}

func newConfigID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf(`ai-%d`, time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func containsModel(models []string, model string) bool {
	for _, one := range models {
		if one == model {
			return true
		}
	}
	return false
}
