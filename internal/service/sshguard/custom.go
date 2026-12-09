// custom.go 面板侧守护自定义配置：手动指定的 SSH 服务名与 SSH 配置源目录。
//
// 为什么由面板持有而不是写进库配置：
//   - 上游守护库的 Info 没有服务名字段，重启时固定用内部探测的 ssh/sshd
//     （库 detect.go / restart.go），透传不进去；
//   - 源目录在「普通配置目录」形态下会被库固定备份源为 /etc/ssh（见 validate.go）。
//
// 因此这两项落在面板 KV（与开关 / 统计同库）：开启时严格校验，守护周期按
// 自定义服务名接管检查与抢救重启（loop.go），源目录作为库的 Source 传入。
package sshguard

import (
	"strings"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/repository/kv"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// 自定义配置 KV 键（与开关 / 统计同属 kvType）
const (
	kvKeyService   = `service`
	kvKeySourceDir = `source_dir`
)

// CustomConfig 面板侧守护自定义配置；字段为空表示该维度按环境自动探测。
type CustomConfig struct {
	Service   string `json:"service"`    // SSH 服务名（systemd 单元名，不含 .service）
	SourceDir string `json:"source_dir"` // SSH 配置源目录（库的 Source，备份与恢复依据）
}

// getCustom 读取自定义配置（KV 缺失或读取失败按未设置处理）。
func getCustom() *CustomConfig {
	c := &CustomConfig{}
	if v, ok, err := kv.New().GetValue(kvType, kvKeyService); err == nil && ok {
		c.Service = NormalizeServiceName(v)
	} else if err != nil {
		logger.Warn(`读取 SSH 守护自定义服务名失败`, zap.Error(err))
	}
	if v, ok, err := kv.New().GetValue(kvType, kvKeySourceDir); err == nil && ok {
		if dir := strings.TrimSpace(v); strings.Compare(dir, ``) != 0 {
			c.SourceDir = cleanPath(dir)
		}
	} else if err != nil {
		logger.Warn(`读取 SSH 守护自定义源目录失败`, zap.Error(err))
	}
	return c
}

// saveCustom 保存自定义配置（空值清除对应键，避免 KV 残留旧值）。
func saveCustom(c *CustomConfig) error {
	if c == nil {
		return nil
	}
	if err := setOrClearKV(kvKeyService, NormalizeServiceName(c.Service)); err != nil {
		return err
	}
	dir := strings.TrimSpace(c.SourceDir)
	if strings.Compare(dir, ``) != 0 {
		dir = cleanPath(dir)
	}
	return setOrClearKV(kvKeySourceDir, dir)
}

// setOrClearKV 写入或清除单个 KV 键。
func setOrClearKV(key, value string) error {
	if strings.Compare(value, ``) == 0 {
		return kv.New().DeleteValue(kvType, key)
	}
	return kv.New().SetValue(kvType, key, value, `string`)
}

// effectiveService 守护实际使用的 SSH 服务名：自定义优先，否则按环境自动探测。
func effectiveService(custom *CustomConfig) string {
	if custom != nil && strings.Compare(custom.Service, ``) != 0 {
		return custom.Service
	}
	if name := NormalizeServiceName(sshs.SSHManagerSvc.ServiceName()); strings.Compare(name, ``) != 0 {
		return name
	}
	return defaultServiceName
}
