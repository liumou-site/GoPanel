// load.go 配置文件加载与环境变量接线。
//
// 优先级（高 → 低）：GOPANEL_ 前缀环境变量 > 通用前缀环境变量（DB_*）
// > 配置文件 > 内置默认值。
//
// 环境变量接线表与 applyEnvOverrides 见 bindings.go；变量名声明见 env.go。
package config

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// applyConfigDefaults 写入「需要区分未配置与显式 false」的默认值。
//
// 布尔开关（远程桌面的 enabled / auto_start_vnc、安装统计的 share）缺省值只能
// 在这里给：viper 的 Unmarshal 无法区分「写了 false」与「没写」。其余字段的默认值
// 仍由 Validate 统一补齐（字符串零值本身可区分）。
func applyConfigDefaults(v *viper.Viper) {
	v.SetDefault("desktop.enabled", true)
	v.SetDefault("desktop.auto_start_vnc", true)
	// 安装统计数据共享默认**开启**（数据只含版本 / 架构 / 应用清单，不含业务数据），
	// 管理员可在「系统设置 → 数据共享」关闭；统计端专用开关默认关闭（普通面板形态）。
	v.SetDefault("statistics.share", true)
	v.SetDefault("statistics.enabled", false)
	v.SetDefault("statistics.remote_url", DefaultStatisticsURL)
	v.SetDefault("statistics.port", DefaultStatisticsPort)
}

// Load 加载配置文件并应用环境变量覆盖（GOPANEL_ 前缀，如 GOPANEL_DB_HOST）。
// path 为空时使用 DefaultConfigFile。
// 文件不存在视为容器形态：返回由环境变量/默认值驱动的配置，不报错。
//
// 优先级（高 → 低）：GOPANEL_ 前缀环境变量 > 通用前缀环境变量（DB_*）
// > 配置文件 > 内置默认值。
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigFile
	}
	v := viper.New()
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	// 关闭自动环境变量：它在「键从未出现在配置里」时不会把环境变量带入 Unmarshal 结果，
	// 会让 GOPANEL_PORT / GOPANEL_DB_TYPE 这类变量静默失效。改为下方显式接线，行为可预期。
	v.AutomaticEnv()
	v.SetConfigFile(path)
	// 布尔型开关的缺省值只能在这里给：viper Unmarshal 无法区分
	// 「配置文件写了 false」与「没写」两种情况，SetDefault 恰好解决这一点
	applyConfigDefaults(v)

	cfg := &Config{ConfigFile: path}
	// #nosec G304 -- 路径为启动参数 / 环境变量指定的配置文件路径
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		cfg.ConfigFound = true
		// 兼容 Windows 编辑器/脚本写入的 UTF-8 BOM
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		if err := v.ReadConfig(bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("解析配置文件 %s 失败: %w", path, err)
		}
	case os.IsNotExist(err):
		// 容器形态：无文件，配置完全由环境变量提供
	default:
		return nil, fmt.Errorf("读取配置文件 %s 失败: %w", path, err)
	}

	applyEnvOverrides(v)
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("解析配置 %s 失败: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}
