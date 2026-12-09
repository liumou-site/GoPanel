// github_accel.go 二进制应用 GitHub 加速设置：KV（system.github_accel）+ 内存缓存。
// 默认值来自 config.toml [github_accel]（启动时注入），系统设置保存的值优先。
package store

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	githubAccelKVKey  = `system.github_accel`
	githubAccelKVType = `system`
)

var (
	githubAccelMu       sync.RWMutex
	githubAccelCache    *settingsstore.GithubAccelSettings
	githubAccelLoaded   bool
	githubAccelDefaults = settingsstore.DefaultGithubAccelSettings()
)

// SetGithubAccelDefaults 注入 config.toml 的默认值（启动时调用一次）。
// 已保存的 KV 设置优先，不会被这里覆盖。
func SetGithubAccelDefaults(cfg settingsstore.GithubAccelSettings) {
	settingsstore.NormalizeGithubAccelSettings(&cfg)
	githubAccelMu.Lock()
	defer githubAccelMu.Unlock()
	githubAccelDefaults = &cfg
	if githubAccelLoaded {
		// 运行时改配置默认值不覆盖用户已保存设置，但清缓存让下次读取重取 KV。
		githubAccelCache, githubAccelLoaded = nil, false
	}
}

// GithubAccelGet 读取当前设置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func GithubAccelGet() *settingsstore.GithubAccelSettings {
	githubAccelMu.RLock()
	cached, loaded := githubAccelCache, githubAccelLoaded
	githubAccelMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	githubAccelMu.Lock()
	defer githubAccelMu.Unlock()
	if githubAccelLoaded && githubAccelCache != nil {
		return githubAccelCache
	}
	githubAccelCache = loadGithubAccelSettings()
	githubAccelLoaded = true
	return githubAccelCache
}

// loadGithubAccelSettings 从 KV 读取；无记录 / 解析失败回退 config.toml 默认值。
func loadGithubAccelSettings() *settingsstore.GithubAccelSettings {
	raw, ok, err := kvrepo.New().GetValue(githubAccelKVType, githubAccelKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultGithubAccelSnapshot()
	}
	cfg := defaultGithubAccelSnapshot()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultGithubAccelSnapshot()
	}
	settingsstore.NormalizeGithubAccelSettings(cfg)
	return cfg
}

// defaultGithubAccelSnapshot 返回默认值的深拷贝。
// 调用方必须已持有 githubAccelMu 写锁（当前仅 loadGithubAccelSettings 使用）。
func defaultGithubAccelSnapshot() *settingsstore.GithubAccelSettings {
	cfg := *githubAccelDefaults
	cfg.Mirrors = append([]string(nil), githubAccelDefaults.Mirrors...)
	return &cfg
}

// GithubAccelSave 保存设置并刷新内存缓存。
func GithubAccelSave(req settingsstore.SaveGithubAccelRequest) (*settingsstore.GithubAccelSettings, error) {
	cfg := &settingsstore.GithubAccelSettings{
		Enabled:                req.Enabled,
		MirrorAPIURL:           req.MirrorAPIURL,
		Mirrors:                req.Mirrors,
		ProbeIntervalMinutes:   req.ProbeIntervalMinutes,
		DownloadTimeoutSeconds: req.DownloadTimeoutSeconds,
		RaceDownload:           req.RaceDownload,
		UpdatedAt:              time.Now().Unix(),
	}
	settingsstore.NormalizeGithubAccelSettings(cfg)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return GithubAccelGet(), err
	}
	if err = kvrepo.New().SetValue(githubAccelKVType, githubAccelKVKey, string(raw), `json`); err != nil {
		return GithubAccelGet(), err
	}
	githubAccelMu.Lock()
	githubAccelCache, githubAccelLoaded = cfg, true
	githubAccelMu.Unlock()
	return cfg, nil
}

// ResetGithubAccelCacheForTest 仅供单测重置缓存与默认值。
func ResetGithubAccelCacheForTest() {
	githubAccelMu.Lock()
	defer githubAccelMu.Unlock()
	githubAccelCache, githubAccelLoaded = nil, false
	githubAccelDefaults = settingsstore.DefaultGithubAccelSettings()
}
