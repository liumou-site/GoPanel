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
	// 堡垒机默认关闭（fail-closed）：开启须登录宿主机后台终端编辑配置文件。
	v.SetDefault("bastion.enabled", false)
	v.SetDefault("desktop.enabled", true)
	v.SetDefault("desktop.auto_start_vnc", true)
	// 安装统计数据共享默认**开启**（数据只含版本 / 架构 / 应用清单，不含业务数据），
	// 管理员可在「系统设置 → 数据共享」关闭；统计端监听端口只在独立入口
	// （cmd/statistics）里使用。
	v.SetDefault("statistics.share", true)
	v.SetDefault("statistics.remote_url", DefaultStatisticsURL)
	v.SetDefault("statistics.port", DefaultStatisticsPort)
	v.SetDefault("statistics.cnb_repo", DefaultCNBRepo)
	v.SetDefault("statistics.github_repo", DefaultGitHubRepo)
	// 容器引擎默认仍走 Docker；Kiri 等运行时由系统设置中的 KV 覆盖。
	v.SetDefault("container_engine.type", "docker")
	v.SetDefault("container_engine.endpoint", "unix:///var/run/docker.sock")
	// GitHub 加速默认开启，节点清单取自本地实测可用的前缀；系统设置 KV 可覆盖。
	v.SetDefault("github_accel.enabled", true)
	v.SetDefault("github_accel.mirror_api_url", "https://proxy-pool.fit2.fun/github")
	v.SetDefault("github_accel.mirrors", []string{
		"https://ghfast.top/", "https://ghp.fit2.fun/", "https://gh.monlor.com/", "https://gh-proxy.com/",
	})
	v.SetDefault("github_accel.probe_interval_minutes", 30)
	v.SetDefault("github_accel.download_timeout_seconds", 600)
	v.SetDefault("github_accel.race_download", false)
	// HTTPS 默认**强制开启**：面板端口直出 TLS，首次启动自动生成自建 CA 与
	// 服务端证书（internal/service/tlscert）。只有显式写 tls_enable = false
	// （或环境变量 GOPANEL_SERVER_TLS_ENABLE=false）才回 HTTP——配置缺失键
	// 视为开启，外部反代 / 内网明文场景必须显式关闭。
	v.SetDefault("server.tls_enable", true)
	// HTTPS 下会话 Cookie 仅经加密通道传输（随 tls_enable 默认开启，同口径显式关闭）
	v.SetDefault("server.cookie_secure", true)
}

// Load 加载配置文件并应用环境变量覆盖（GOPANEL_ 前缀，如 GOPANEL_DB_HOST）。
// path 为空时使用 DefaultConfigFile。
// 文件不存在视为无配置文件形态：返回由环境变量 / 默认值驱动的配置，不报错。
//
// 优先级（高 → 低）：GOPANEL_ 前缀环境变量 > 通用前缀环境变量（DB_*）
// > 配置文件 > 内置默认值。
func Load(path string) (*Config, error) {
	if strings.Compare(path, "") == 0 {
		path = DefaultConfigFile
	}
	v := viper.New()
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	// 关闭自动环境变量：它在「键从未出现在配置里」时不会把环境变量带入 Unmarshal 结果，
	// 会让 GOPANEL_SERVER_PORT / GOPANEL_DB_TYPE 这类变量静默失效。改为下方显式接线，行为可预期。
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
		// 无配置文件形态：配置完全由环境变量 / 默认值提供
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
