// config_path_store.go 配置路径的内存缓存与 KV 持久化。
// 从 config_path.go 抽离以控制单文件行数。
package configpath

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou.site/GoPanel/internal/repository/kv"
)

func unixNow() uint { return uint(time.Now().Unix()) }

// configPathData 自定义路径的持久化数据
type configPathData struct {
	// Paths 自定义路径，键：nginx.config / nginx.html / caddy.config / caddy.html
	Paths map[string]string `json:"paths"`
	// Detect 是否启用「自定义缺失时」的自动探测，默认 true
	Detect bool `json:"detect"`
}

// defaultConfigPathData 默认数据（无自定义路径、自动探测开启）
func defaultConfigPathData() *configPathData {
	return &configPathData{Paths: map[string]string{}, Detect: true}
}

// loadConfigPathData 读取自定义路径配置（内存缓存 + 数据库未就绪兜底）
func loadConfigPathData() *configPathData {
	configPathMu.RLock()
	if configPathLoaded {
		data := configPathCache
		configPathMu.RUnlock()
		return data
	}
	configPathMu.RUnlock()

	configPathMu.Lock()
	defer configPathMu.Unlock()
	if configPathLoaded {
		return configPathCache
	}
	data := defaultConfigPathData()
	if raw, err := readConfigPathKV(); err == nil && len(raw) > 0 {
		stored := &configPathData{}
		if jerr := json.Unmarshal([]byte(raw), stored); jerr == nil {
			for key, value := range stored.Paths {
				if strings.TrimSpace(value) != `` {
					data.Paths[key] = value
				}
			}
			data.Detect = stored.Detect
		}
	}
	configPathCache = data
	configPathLoaded = true
	return data
}

// saveConfigPathData 写入 KV（不存在则创建）并刷新内存缓存
func saveConfigPathData(data *configPathData) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(configPathKVType, configPathKVKey, string(raw), `json`); err != nil {
		return err
	}
	configPathMu.Lock()
	configPathCache = data
	configPathLoaded = true
	configPathMu.Unlock()
	return nil
}

// readConfigPathKV 从 KV 读取原始 JSON（数据库未就绪时返回错误；不存在返回空串）
func readConfigPathKV() (string, error) {
	raw, ok, err := kvrepo.New().GetValue(configPathKVType, configPathKVKey)
	if err != nil {
		return ``, err
	}
	if !ok {
		return ``, nil
	}
	return raw, nil
}

// ResetConfigPathCache 清空内存缓存（测试与配置重载用）
func ResetConfigPathCache() {
	configPathMu.Lock()
	configPathCache = nil
	configPathLoaded = false
	configPathMu.Unlock()
}

var (
	configPathMu     sync.RWMutex
	configPathCache  *configPathData
	configPathLoaded bool
)
