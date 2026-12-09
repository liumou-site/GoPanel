// pull_strategy.go 拉取策略设置：多站并行竞速（默认）还是串行兜底。
//
// 实测（guacamole/guacd:latest，隔离冷启动）：并行 ~6.4s，串行受首个站点影响
// 24s~2m；并行同时更稳定。因此默认并行，仍保留串行给偏好「少并发、少带宽」的用户。
package container

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	// PullStrategyParallel 多站并行竞速（默认）。
	PullStrategyParallel = `parallel`
	// PullStrategySerial 按站点顺序逐个尝试，失败再兜底下一个。
	PullStrategySerial = `serial`

	pullStrategyKVKey  = `system.docker_pull_strategy`
	pullStrategyKVType = `system`
)

var (
	pullStrategyMu     sync.RWMutex
	pullStrategyCache  *settingsdata.PullStrategySettings
	pullStrategyLoaded bool
)

func defaultPullStrategySettings() *settingsdata.PullStrategySettings {
	return &settingsdata.PullStrategySettings{Strategy: PullStrategyParallel}
}

// PullStrategyGet 读取拉取策略（未加载时从 KV 载入，数据库不可用时回退默认值）。
func PullStrategyGet() settingsdata.PullStrategySettings {
	pullStrategyMu.RLock()
	cached, loaded := pullStrategyCache, pullStrategyLoaded
	pullStrategyMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	pullStrategyMu.Lock()
	defer pullStrategyMu.Unlock()
	if pullStrategyLoaded {
		if pullStrategyCache != nil {
			return *pullStrategyCache
		}
		return *defaultPullStrategySettings()
	}
	pullStrategyCache = loadPullStrategySettings()
	pullStrategyLoaded = true
	return *pullStrategyCache
}

func loadPullStrategySettings() *settingsdata.PullStrategySettings {
	raw, ok, err := kvrepo.New().GetValue(pullStrategyKVType, pullStrategyKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultPullStrategySettings()
	}
	cfg := defaultPullStrategySettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultPullStrategySettings()
	}
	cfg.Strategy = NormalizePullStrategy(cfg.Strategy)
	return cfg
}

// PullStrategySave 保存拉取策略并刷新内存缓存。
func PullStrategySave(raw string) (settingsdata.PullStrategySettings, error) {
	strategy, err := ValidatePullStrategy(raw)
	if err != nil {
		return PullStrategyGet(), err
	}
	cfg := &settingsdata.PullStrategySettings{Strategy: strategy, UpdatedAt: time.Now().Unix()}
	data, err := json.Marshal(cfg)
	if err != nil {
		return PullStrategyGet(), err
	}
	if err = kvrepo.New().SetValue(pullStrategyKVType, pullStrategyKVKey, string(data), `json`); err != nil {
		return PullStrategyGet(), err
	}
	pullStrategyMu.Lock()
	pullStrategyCache = cfg
	pullStrategyLoaded = true
	pullStrategyMu.Unlock()
	return *cfg, nil
}

// NormalizePullStrategy 归一化策略：空值按默认并行；无法识别返回空串（交由校验报错）。
func NormalizePullStrategy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ``, PullStrategyParallel:
		return PullStrategyParallel
	case PullStrategySerial:
		return PullStrategySerial
	default:
		return ``
	}
}

// ValidatePullStrategy 校验策略取值（留空表示使用默认的并行竞速）。
func ValidatePullStrategy(raw string) (string, error) {
	strategy := NormalizePullStrategy(raw)
	if strings.Compare(strategy, ``) == 0 {
		return ``, fmt.Errorf(`拉取策略不合法（可选 %s / %s）: %s`, PullStrategyParallel, PullStrategySerial, strings.TrimSpace(raw))
	}
	return strategy, nil
}
