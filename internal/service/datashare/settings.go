// settings.go 面板侧「数据共享」设置的读写（KV 持久化 + 内存缓存）。
//
// 与系统设置其它组同口径（见 service/settings/access.go）：配置存 KV，
// 首次读取时载入缓存，写入后立即刷新。区别只有一点——**缺省是开启**：
// 从未保存过时按「共享」处理，默认值与 config 的 [statistics] share 同源。
package datashare

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	sharedata "cnb.cool/liumou178/GoPanel/internal/model/datashare"

	"cnb.cool/liumou178/GoPanel/internal/config"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	// settingsKVKey 数据共享设置（KV 键）
	settingsKVKey = `system.datashare`
	// settingsKVType 数据共享设置（KV 类型）
	settingsKVType = `system`
	// DefaultAppKey 上报的产品键（与统计端默认值一致）
	DefaultAppKey = `gopanel`
)

var (
	settingsMu     sync.RWMutex
	settingsCache  *sharedata.Settings
	settingsLoaded bool
	// settingsDefaultRemote 进程配置里的默认上报地址（装配层经 SetDefaultRemote 注入）。
	// 为什么不直接读 config 常量：统计端地址是**运行期配置**（[statistics] remote_url
	// / GOPANEL_STATISTICS_REMOTE_URL），写死官方地址会让自建统计端永远收不到数据。
	settingsDefaultRemote = config.DefaultStatisticsURL
)

// SetDefaultRemote 注入进程配置里的默认上报地址（启动编排调用一次）。
func SetDefaultRemote(remote string) {
	remote = normalizeRemoteURL(remote)
	if strings.Compare(remote, ``) == 0 {
		remote = config.DefaultStatisticsURL
	}
	settingsMu.Lock()
	settingsDefaultRemote = remote
	settingsMu.Unlock()
}

// DefaultRemote 当前进程配置里的默认上报地址。
func DefaultRemote() string {
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	return settingsDefaultRemote
}

// defaultRemoteLocked 默认地址（**调用方已持锁**时用，避免 RWMutex 不可重入导致的死锁）。
func defaultRemoteLocked() string { return settingsDefaultRemote }

// defaultSettings 默认设置：共享开启、上报进程配置指定的统计端（自行取锁）。
func defaultSettings() *sharedata.Settings {
	return defaultSettingsWith(DefaultRemote())
}

// defaultSettingsLocked 默认设置（调用方已持锁）。
func defaultSettingsLocked() *sharedata.Settings {
	return defaultSettingsWith(defaultRemoteLocked())
}

// defaultSettingsWith 默认设置（给定默认地址）。
func defaultSettingsWith(remote string) *sharedata.Settings {
	return &sharedata.Settings{Share: true, RemoteURL: remote, UpdatedAt: 0}
}

// SettingsGet 读取设置（未保存过时回退默认值；数据库不可用时同样回退）。
func SettingsGet() sharedata.Settings {
	settingsMu.RLock()
	cached, loaded := settingsCache, settingsLoaded
	settingsMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if settingsLoaded {
		if settingsCache != nil {
			return *settingsCache
		}
		return *defaultSettingsLocked()
	}
	// ⚠️ loadSettings 内部**不能**再走 SettingsGet / DefaultRemote：
	//    这里已经持有写锁，RWMutex 不可重入，重入即死锁（本地踩过一次）
	settingsCache = loadSettingsLocked()
	settingsLoaded = true
	return *settingsCache
}

// loadSettingsLocked 从 KV 读取设置；无记录 / 解析失败回退默认值（调用方已持写锁）。
func loadSettingsLocked() *sharedata.Settings {
	cfg := defaultSettingsLocked()
	raw, ok, err := kvrepo.New().GetValue(settingsKVType, settingsKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return cfg
	}
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultSettingsLocked()
	}
	if strings.Compare(strings.TrimSpace(cfg.RemoteURL), ``) == 0 {
		cfg.RemoteURL = defaultRemoteLocked()
	}
	return cfg
}

// SettingsSave 保存设置并刷新缓存（上报地址留空时回退进程配置的默认地址）。
func SettingsSave(req *sharedata.SaveRequest) (sharedata.Settings, error) {
	cfg := defaultSettings()
	cfg.Share = req.Share
	if remote := normalizeRemoteURL(req.RemoteURL); strings.Compare(remote, ``) != 0 {
		cfg.RemoteURL = remote
	}
	cfg.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(cfg)
	if err != nil {
		return sharedata.Settings{}, err
	}
	if err = kvrepo.New().SetValue(settingsKVType, settingsKVKey, string(data), `json`); err != nil {
		return sharedata.Settings{}, err
	}
	settingsMu.Lock()
	settingsCache = cfg
	settingsLoaded = true
	settingsMu.Unlock()
	return *cfg, nil
}

// normalizeRemoteURL 去空白与末尾斜杠。
func normalizeRemoteURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), `/`)
}

// RemoteURL 当前生效的上报地址。
//
// 优先级：设置页保存过的地址 > 进程配置里的默认地址（[statistics] remote_url，
// 含 GOPANEL_STATISTICS_REMOTE_URL 覆盖）> 内置官方地址。
func RemoteURL() string {
	if remote := normalizeRemoteURL(SettingsGet().RemoteURL); strings.Compare(remote, ``) != 0 {
		return remote
	}
	return DefaultRemote()
}
