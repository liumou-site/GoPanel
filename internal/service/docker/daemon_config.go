// daemon_config.go Docker 守护进程配置（daemon.json）读写。
//
// 二进制宿主机安装：直接读写本机 /etc/docker/daemon.json。
package docker

import (
	"encoding/json"
	"fmt"
	"os"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// DaemonConfig Docker 守护进程配置（对应 /etc/docker/daemon.json）。
//
// 只暴露面板常用字段；未列出的字段在更新时保留原值（合并写入）。
type DaemonConfig struct {
	// RegistryMirrors 镜像加速 URL 列表
	RegistryMirrors []string `json:"registry-mirrors"`
	// CgroupDriver cgroupfs / systemd
	CgroupDriver string `json:"cgroup-driver"`
	// Iptables 是否启用 iptables 规则自动配置
	Iptables bool `json:"iptables"`
	// LiveRestore 守护进程崩溃时保留运行容器
	LiveRestore bool `json:"live-restore"`
	// LogMaxSize 日志单文件大小（如 "10m"）
	LogMaxSize string `json:"log-max-size,omitempty"`
	// LogMaxFile 日志保留份数
	LogMaxFile int `json:"log-max-file,omitempty"`
	// DataRoot Docker 数据根目录
	DataRoot string `json:"data-root,omitempty"`
}

// daemonJSONPath 解析 daemon.json 在当前环境下的路径（本机 /etc/docker/daemon.json）。
func daemonJSONPath() string {
	return `/etc/docker/daemon.json`
}

// GetDaemonConfig 读取宿主机 Docker 守护进程配置。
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
	return cfg, nil
}

// UpdateDaemonConfig 合并更新 daemon.json（保留未提及字段）。
func (s *Service) UpdateDaemonConfig(in *DaemonConfig) error {
	path := daemonJSONPath()
	// 读现有配置
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	merged := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &merged)
	}
	// 写入面板管理的字段
	if len(in.RegistryMirrors) > 0 {
		merged[`registry-mirrors`] = in.RegistryMirrors
	} else {
		delete(merged, `registry-mirrors`)
	}
	if in.CgroupDriver != `` {
		merged[`cgroup-driver`] = in.CgroupDriver
	}
	merged[`iptables`] = in.Iptables
	merged[`live-restore`] = in.LiveRestore
	if in.LogMaxSize != `` || in.LogMaxFile > 0 {
		logOpts, _ := merged[`log-opts`].(map[string]any)
		if logOpts == nil {
			logOpts = map[string]any{}
		}
		if in.LogMaxSize != `` {
			logOpts[`max-size`] = in.LogMaxSize
		}
		if in.LogMaxFile > 0 {
			logOpts[`max-file`] = fmt.Sprintf(`%d`, in.LogMaxFile)
		}
		merged[`log-opts`] = logOpts
	}
	if in.DataRoot != `` {
		merged[`data-root`] = in.DataRoot
	}
	out, err := json.MarshalIndent(merged, ``, `  `)
	if err != nil {
		return fmt.Errorf(`序列化 daemon.json 失败: %w`, err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		logger.Error(`写入 daemon.json 失败`, zap.String(`path`, path), zap.Error(err))
		return fmt.Errorf(`写入 daemon.json 失败: %w`, err)
	}
	logger.Info(`daemon.json 已更新，需重启 Docker 生效`, zap.String(`path`, path))
	return nil
}
