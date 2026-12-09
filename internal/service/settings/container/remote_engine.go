// remote_engine.go 远程容器引擎的显式纳管（KV 持久化 + 候选合并）。
//
// 只保存 tcp://主机:端口 端点，添加前由调用方做连通性探测；已纳管的远程引擎
// 进入 DetectEngines 候选，可设为默认引擎并参与多引擎聚合与按端点操作。
package container

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	remoteEnginesKVKey  = `system.docker_remote_engines`
	remoteEnginesKVType = `system`
	remoteEnginesMax    = 16
	remoteLabelMaxLen   = 32
)

var (
	remoteEnginesMu     sync.RWMutex
	remoteEnginesCache  settingsdata.RemoteEngines
	remoteEnginesLoaded bool
)

// ResetRemoteEnginesForTest 清空内存缓存（单测注入 KV 后调用）。
func ResetRemoteEnginesForTest() {
	remoteEnginesMu.Lock()
	defer remoteEnginesMu.Unlock()
	remoteEnginesCache = settingsdata.RemoteEngines{}
	remoteEnginesLoaded = false
}

// RemoteEnginesGet 读取显式纳管的远程引擎列表（带内存缓存）。
func RemoteEnginesGet() settingsdata.RemoteEngines {
	remoteEnginesMu.RLock()
	if remoteEnginesLoaded {
		defer remoteEnginesMu.RUnlock()
		return remoteEnginesCache
	}
	remoteEnginesMu.RUnlock()

	remoteEnginesMu.Lock()
	defer remoteEnginesMu.Unlock()
	return loadRemoteEnginesLocked()
}

// SaveRemoteEngine 校验并保存（按端点去重覆盖）。
func SaveRemoteEngine(input settingsdata.RemoteEngine) error {
	engine, err := ValidateRemoteEngine(input)
	if err != nil {
		return err
	}
	remoteEnginesMu.Lock()
	defer remoteEnginesMu.Unlock()
	list := loadRemoteEnginesLocked()
	replaced := false
	for i := range list.Engines {
		if strings.EqualFold(list.Engines[i].Endpoint, engine.Endpoint) {
			list.Engines[i] = engine
			replaced = true
			break
		}
	}
	if !replaced {
		if len(list.Engines) >= remoteEnginesMax {
			return fmt.Errorf(`远程引擎最多纳管 %d 个`, remoteEnginesMax)
		}
		list.Engines = append(list.Engines, engine)
	}
	return saveRemoteEnginesLocked(list)
}

// RemoteEngineRemove 按端点移除纳管；不存在时报错。
func RemoteEngineRemove(endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	remoteEnginesMu.Lock()
	defer remoteEnginesMu.Unlock()
	list := loadRemoteEnginesLocked()
	kept := make([]settingsdata.RemoteEngine, 0, len(list.Engines))
	found := false
	for _, item := range list.Engines {
		if strings.EqualFold(item.Endpoint, endpoint) {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return fmt.Errorf(`远程引擎 %s 未纳管`, endpoint)
	}
	list.Engines = kept
	return saveRemoteEnginesLocked(list)
}

// IsRemoteEndpoint 端点是否为 tcp 远程地址。
func IsRemoteEndpoint(endpoint string) bool {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed == nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, `tcp`)
}

// RemoteEngineHost 从 tcp 端点取主机部分，供表格「归属」列展示。
func RemoteEngineHost(endpoint string) string {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return ``
	}
	return parsed.Host
}

// ValidateRemoteEngine 校验远程引擎输入：名称、类型与 tcp 端点。
func ValidateRemoteEngine(input settingsdata.RemoteEngine) (settingsdata.RemoteEngine, error) {
	label := strings.TrimSpace(input.Label)
	if strings.Compare(label, ``) == 0 || len(label) > remoteLabelMaxLen {
		return settingsdata.RemoteEngine{}, fmt.Errorf(`引擎名称不能为空且不超过 %d 字符`, remoteLabelMaxLen)
	}
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if !isSupportedKind(kind) {
		return settingsdata.RemoteEngine{}, fmt.Errorf(`不支持的容器引擎类型：%s`, input.Kind)
	}
	endpoint, err := ValidateRuntimeEndpoint(input.Endpoint)
	if err != nil {
		return settingsdata.RemoteEngine{}, err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || !strings.EqualFold(parsed.Scheme, `tcp`) {
		return settingsdata.RemoteEngine{}, fmt.Errorf(`远程引擎仅支持 tcp://主机:端口 端点`)
	}
	return settingsdata.RemoteEngine{Label: label, Kind: kind, Endpoint: endpoint}, nil
}

// loadRemoteEnginesLocked 无锁读 KV（调用方必须已持有 remoteEnginesMu 写锁）。
func loadRemoteEnginesLocked() settingsdata.RemoteEngines {
	if remoteEnginesLoaded {
		return remoteEnginesCache
	}
	loaded := settingsdata.RemoteEngines{}
	if raw, ok, err := kvrepo.New().GetValue(remoteEnginesKVType, remoteEnginesKVKey); err == nil && ok {
		_ = json.Unmarshal([]byte(raw), &loaded)
	}
	remoteEnginesCache = loaded
	remoteEnginesLoaded = true
	return loaded
}

// saveRemoteEnginesLocked 整体覆盖写入并刷新缓存（调用方必须已持有写锁）。
func saveRemoteEnginesLocked(list settingsdata.RemoteEngines) error {
	list.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := kvrepo.New().SetValue(remoteEnginesKVType, remoteEnginesKVKey, string(data), `json`); err != nil {
		return err
	}
	remoteEnginesCache = list
	remoteEnginesLoaded = true
	return nil
}
