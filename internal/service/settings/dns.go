// Package settings 系统设置服务（表驱动：配置按组存于框架 gopanel_kv）。
//
// 本包当前实现「自定义 DNS」组：配置持久化 + 应用到系统 resolv.conf。
//   - 保存即应用：启用时把自定义 DNS 写入 /etc/resolv.conf（可逆，保留原
//     nameserver 为注释），关闭或恢复时移除自定义块并还原原配置；
//   - 部署形态：二进制宿主机安装，直接读写本机 /etc/resolv.conf；
//   - 数据库未就绪时回退默认配置，不影响启动。
package settings

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	dnsKVKey  = `system.dns`
	dnsKVType = `system`
	// MaxDnsServers 单个配置最多允许的 DNS 服务器数量
	MaxDnsServers = 5
)

var (
	dnsMu     sync.RWMutex
	dnsCache  *settingsdata.DnsSettings
	dnsLoaded bool
)

// defaultDnsSettings 默认配置：关闭自定义 DNS
func defaultDnsSettings() *settingsdata.DnsSettings {
	return &settingsdata.DnsSettings{Enabled: false, Servers: []string{}}
}

// DnsSettingsGet 读取当前配置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func DnsSettingsGet() *settingsdata.DnsSettings {
	dnsMu.RLock()
	cached, loaded := dnsCache, dnsLoaded
	dnsMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	dnsMu.Lock()
	defer dnsMu.Unlock()
	if dnsLoaded {
		return dnsCache
	}
	dnsCache = loadDnsSettings()
	dnsLoaded = true
	return dnsCache
}

// loadDnsSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadDnsSettings() *settingsdata.DnsSettings {
	raw, ok, err := kvrepo.New().GetValue(dnsKVType, dnsKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultDnsSettings()
	}
	cfg := defaultDnsSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultDnsSettings()
	}
	if cfg.Servers == nil {
		cfg.Servers = []string{}
	}
	return cfg
}

// saveDnsSettings 写入 KV 并刷新内存缓存。
func saveDnsSettings(cfg *settingsdata.DnsSettings) error {
	if cfg == nil {
		cfg = defaultDnsSettings()
	}
	if cfg.Servers == nil {
		cfg.Servers = []string{}
	}
	cfg.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(dnsKVType, dnsKVKey, string(raw), `json`); err != nil {
		return err
	}
	dnsMu.Lock()
	dnsCache = cfg
	dnsLoaded = true
	dnsMu.Unlock()
	return nil
}

// NormalizeServers 清洗并校验服务器地址（仅支持 IPv4）：去空白、去重、校验合法性。
func NormalizeServers(servers []string) ([]string, error) {
	seen := make(map[string]bool, len(servers))
	out := make([]string, 0, len(servers))
	for _, raw := range servers {
		s := strings.TrimSpace(raw)
		if strings.Compare(s, ``) == 0 {
			continue
		}
		ip := net.ParseIP(s)
		if ip == nil || ip.To4() == nil {
			return nil, fmt.Errorf(`仅支持 IPv4 地址：%s`, s)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) > MaxDnsServers {
		return nil, fmt.Errorf(`DNS 服务器数量最多 %d 个`, MaxDnsServers)
	}
	return out, nil
}

// DnsSaveAndApply 保存自定义 DNS 配置并应用到系统。
// 启用：写入 resolv.conf 自定义块；关闭：移除自定义块并还原原配置。
func DnsSaveAndApply(req *settingsdata.SaveRequest) (*settingsdata.StateResponse, error) {
	servers, err := NormalizeServers(req.Servers)
	if err != nil {
		return nil, err
	}
	if req.Enabled && len(servers) == 0 {
		return nil, fmt.Errorf(`启用自定义 DNS 时至少需要填写一个服务器地址`)
	}
	cfg := &settingsdata.DnsSettings{Enabled: req.Enabled, Servers: servers}
	if err := saveDnsSettings(cfg); err != nil {
		return nil, err
	}
	if err := applyResolvConf(resolvConfPath(), cfg.Enabled, cfg.Servers); err != nil {
		return nil, fmt.Errorf(`应用 DNS 配置失败：%w`, err)
	}
	return DnsState(), nil
}

// DnsRevert 恢复系统默认 DNS：还原 resolv.conf 并将配置置为关闭（保留服务器列表便于重新启用）。
func DnsRevert() (*settingsdata.StateResponse, error) {
	cfg := DnsSettingsGet()
	if cfg == nil {
		cfg = defaultDnsSettings()
	}
	cfg.Enabled = false
	if err := saveDnsSettings(cfg); err != nil {
		return nil, err
	}
	if err := applyResolvConf(resolvConfPath(), false, nil); err != nil {
		return nil, fmt.Errorf(`恢复 DNS 配置失败：%w`, err)
	}
	return DnsState(), nil
}

// DnsState 组装当前状态视图（配置 / 是否已应用 / 当前生效 nameserver / 路径 / 环境提示）。
func DnsState() *settingsdata.StateResponse {
	cfg := DnsSettingsGet()
	if cfg == nil {
		cfg = defaultDnsSettings()
	}
	path := resolvConfPath()
	warnings := []string{}
	if info, err := osLstat(path); err == nil && info.Mode()&osModeSymlink != 0 {
		warnings = append(warnings, `检测到 `+path+` 是符号链接（通常由 systemd-resolved / NetworkManager 管理），应用自定义 DNS 会将其替换为普通文件，系统组件重启后可能覆盖设置`)
	}
	return &settingsdata.StateResponse{
		Settings:           *cfg,
		Applied:            cfg.Enabled && resolvConfApplied(path, cfg.Servers),
		CurrentNameservers: currentNameservers(path),
		Path:               path,
		Warnings:           warnings,
	}
}
