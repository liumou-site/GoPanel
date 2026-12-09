// access.go 访问地址设置：持久化于 KV（system.access）+ 校验。
//
// 用途：已安装应用卡片上的端口可点击跳转，面板按「访问地址」+ 端口拼接 URL
// （如访问地址 http://192.168.1.10:12395、端口 8080 → http://192.168.1.10:8080）。
// 访问地址只为「协议 + 主机[:端口]」，不允许携带路径；留空表示未配置。
package settings

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	accessKVKey  = `system.access`
	accessKVType = `system`
	// MaxAccessAddressLen 访问地址允许的最大长度
	MaxAccessAddressLen = 200
)

var (
	accessMu     sync.RWMutex
	accessCache  *settingsdata.AccessSettings
	accessLoaded bool
)

// defaultAccessSettings 默认配置：未配置访问地址。
func defaultAccessSettings() *settingsdata.AccessSettings {
	return &settingsdata.AccessSettings{Address: ``}
}

// AccessGet 读取访问地址配置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func AccessGet() settingsdata.AccessSettings {
	accessMu.RLock()
	cached, loaded := accessCache, accessLoaded
	accessMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	accessMu.Lock()
	defer accessMu.Unlock()
	if accessLoaded {
		if accessCache != nil {
			return *accessCache
		}
		return *defaultAccessSettings()
	}
	accessCache = loadAccessSettings()
	accessLoaded = true
	return *accessCache
}

// loadAccessSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadAccessSettings() *settingsdata.AccessSettings {
	raw, ok, err := kvrepo.New().GetValue(accessKVType, accessKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultAccessSettings()
	}
	cfg := defaultAccessSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultAccessSettings()
	}
	return cfg
}

// AccessSave 保存访问地址（留空表示清除）并刷新内存缓存。
func AccessSave(raw string) error {
	addr, err := ValidateAccessAddress(raw)
	if err != nil {
		return err
	}
	cfg := defaultAccessSettings()
	cfg.Address = addr
	cfg.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(accessKVType, accessKVKey, string(data), `json`); err != nil {
		return err
	}
	accessMu.Lock()
	accessCache = cfg
	accessLoaded = true
	accessMu.Unlock()
	return nil
}

// NormalizeAccessAddress 清洗访问地址：去首尾空白与末尾斜杠。
func NormalizeAccessAddress(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), `/`)
}

// ValidateAccessAddress 校验并规范化访问地址（允许为空 = 未配置）：
// 仅接受「协议 + 主机[:端口]」，不允许携带路径 / 查询参数；拒绝控制字符。
func ValidateAccessAddress(raw string) (string, error) {
	addr := NormalizeAccessAddress(raw)
	if strings.Compare(addr, ``) == 0 {
		return ``, nil
	}
	if len(addr) > MaxAccessAddressLen {
		return ``, fmt.Errorf(`访问地址过长（最多 %d 字符）`, MaxAccessAddressLen)
	}
	if strings.ContainsAny(addr, "\n\r\t\v\f") {
		return ``, fmt.Errorf(`访问地址不能包含空白或控制字符`)
	}
	parsed, err := url.Parse(withAccessScheme(addr))
	if err != nil || strings.Compare(parsed.Hostname(), ``) == 0 {
		return ``, fmt.Errorf(`访问地址缺少主机名（如 http://192.168.1.10:12395 或 https://panel.example.com）`)
	}
	if (strings.Compare(parsed.Path, ``) != 0 && strings.Compare(parsed.Path, `/`) != 0) || strings.Compare(parsed.RawQuery, ``) != 0 || strings.Compare(parsed.Fragment, ``) != 0 {
		return ``, fmt.Errorf(`访问地址只需填写协议与主机（不要带路径），如 http://192.168.1.10:12395`)
	}
	return addr, nil
}

// withAccessScheme 缺少协议前缀时补 http://（用户常直接填 IP 或 host:port）。
func withAccessScheme(value string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(value), `/`)
	if strings.HasPrefix(trimmed, `http://`) || strings.HasPrefix(trimmed, `https://`) {
		return trimmed
	}
	return `http://` + trimmed
}
