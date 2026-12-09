package aiassistant

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

func providerName(p aidata.Provider) string {
	for _, item := range Providers() {
		if strings.Compare(string(item.ID), string(p)) == 0 {
			return item.Name
		}
	}
	return `AI 服务`
}

// maskKey 生成接口可回显的脱敏预览，绝不返回密钥明文。
func maskKey(plain string) string {
	value := strings.TrimSpace(plain)
	if strings.Compare(value, ``) == 0 {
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
		if strings.Compare(one, model) == 0 {
			return true
		}
	}
	return false
}
