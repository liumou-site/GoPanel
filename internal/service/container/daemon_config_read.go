// daemon_config_read.go 读取 /etc/docker/daemon.json 并解析为面板结构体。
//
// 从 daemon_config.go 拆出（单文件 ≤ 300 行门禁）：读的重点是「文件里写了什么
// 就吃什么，没写就按 Docker 的真实缺省值解释」，与写入那一半的
// 「合并 / 删键 / 校验」是两套判断，分开后改读取口径不会碰到写入逻辑。
package container

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// GetDaemonConfig 读取宿主机 Docker 守护进程配置。
//
// 注意：返回的是**文件里写了什么**，不是 Docker 实际用什么 —— 后者见
// GetDaemonStatus。配置页必须把两者都摆出来，用户才分得清
// 「我没配」与「我配了但没生效」。
func (s *Service) GetDaemonConfig() (*DaemonConfig, error) {
	path := daemonJSONPath()
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// 配置文件不存在返回空配置
			return &DaemonConfig{Iptables: true}, nil
		}
		logger.Error(`读取 daemon.json 失败`, zap.String(`path`, path), zap.Error(err))
		return nil, fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, fmt.Errorf(`解析 daemon.json 失败: %w`, err)
	}
	cfg := parseDaemonConfig(rawMap)
	readDockerIPv6(rawMap, cfg)
	return cfg, nil
}

// parseDaemonConfig 把 daemon.json 的裸 map 转成面板结构体。
//
// iptables 的缺省值是 true（Docker 默认开），其余布尔项默认关：
// 与文件里「没写」时的真实含义对齐，界面上不会出现「没写却显示已开」。
func parseDaemonConfig(rawMap map[string]any) *DaemonConfig {
	cfg := &DaemonConfig{Iptables: true}
	if v, ok := rawMap[`registry-mirrors`].([]any); ok {
		for _, item := range v {
			if s, ok := item.(string); ok {
				cfg.RegistryMirrors = append(cfg.RegistryMirrors, s)
			}
		}
	}
	if v, ok := rawMap[`cgroup-driver`].(string); ok {
		cfg.CgroupDriver = v
	}
	if v, ok := rawMap[`iptables`].(bool); ok {
		cfg.Iptables = v
	}
	if v, ok := rawMap[`live-restore`].(bool); ok {
		cfg.LiveRestore = v
	}
	if v, ok := rawMap[`log-opts`].(map[string]any); ok {
		if size, ok := v[`max-size`].(string); ok {
			cfg.LogMaxSize = size
		}
		if file, ok := v[`max-file`].(string); ok {
			var n int
			if _, err := fmt.Sscanf(file, `%d`, &n); err == nil {
				cfg.LogMaxFile = n
			}
		}
	}
	if v, ok := rawMap[`data-root`].(string); ok {
		cfg.DataRoot = v
	}
	readDockerRuntime(rawMap, cfg)
	return cfg
}

// readDockerRuntime 读 daemon.json 里的存储 / 网络 / 并发 / ulimit 字段。
//
// 与 readDockerIPv6 分开：IPv6 那几个字段有「值不同才写」的联动规则，
// 这里只做纯读取，混在一起会让写入逻辑被无关字段淹没。
func readDockerRuntime(rawMap map[string]any, cfg *DaemonConfig) {
	if v, ok := rawMap[`storage-driver`].(string); ok {
		cfg.StorageDriver = v
	}
	if v, ok := rawMap[`default-address-pool`].(map[string]any); ok {
		if base, ok := v[`base`].(string); ok {
			cfg.DefaultAddressPool = base
		}
		if size, ok := v[`size`].(float64); ok {
			cfg.DefaultAddressPoolSize = int(size)
		}
	}
	if v, ok := rawMap[`bip`].(string); ok {
		cfg.BIP = v
	}
	if v, ok := rawMap[`max-concurrent-downloads`].(float64); ok {
		cfg.MaxConcurrentDownloads = int(v)
	}
	if v, ok := rawMap[`max-concurrent-uploads`].(float64); ok {
		cfg.MaxConcurrentUploads = int(v)
	}
	if v, ok := rawMap[`default-ulimits`].(map[string]any); ok {
		limits := map[string]string{}
		for key, item := range v {
			limits[key] = ulimitText(item)
		}
		if len(limits) > 0 {
			cfg.DefaultULimits = limits
		}
	}
}

// ulimitText 把 default-ulimits 的单个取值转成展示文本。
//
// Docker 允许两种写法：数字（`nofile: 65535`）与对象
// （`nofile: {name: nofile, soft: 1024, hard: 65535}`），
// 面板展示统一收敛成 `soft/hard` 或数字。
func ulimitText(v any) string {
	switch val := v.(type) {
	case float64:
		return fmt.Sprintf(`%d`, int(val))
	case map[string]any:
		soft := numberText(val[`soft`])
		hard := numberText(val[`hard`])
		if strings.Compare(soft, ``) != 0 && strings.Compare(hard, ``) != 0 {
			return soft + `/` + hard
		}
		return soft + hard
	default:
		return fmt.Sprintf(`%v`, v)
	}
}

// numberText 把 JSON 数字转成整数字符串（非数字返回空串）
func numberText(v any) string {
	if n, ok := v.(float64); ok {
		return fmt.Sprintf(`%d`, int(n))
	}
	return ``
}
