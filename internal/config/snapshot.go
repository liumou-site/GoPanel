// snapshot.go 启动自检：环境变量清单、快照与配置摘要（供启动编排打印排障信息）。
package config

import (
	"fmt"
	"os"
	"strings"
)

// Summary 返回配置摘要（登录口令等敏感字段脱敏），用于启动自检日志。
func (c *Config) Summary() string {
	return fmt.Sprintf("config=%s install_dir=%s server.port=%d db[%s] sys.env=%s",
		c.ConfigFile, c.InstallDir, c.Server.Port, c.DB.Summary(), c.Sys.Env)
}

// EnvKeys 启动自检列表：所有参与启动的环境变量（未设置时也会列出）。
// 用于排障时一眼看出「变量没设置」还是「设置了但优先级 / 键名不对」。
var EnvKeys = []string{
	EnvSysEnv,
	EnvConfigFile,
	EnvInstallDir,
	EnvServerPort,
	"GOPANEL_DB_TYPE", "GOPANEL_DB_HOST", "GOPANEL_DB_PORT",
	"GOPANEL_DB_USER", "GOPANEL_DB_PASSWORD", EnvDBDatabase,
	"GOPANEL_DB_PREFIX", "GOPANEL_DB_DEBUG",
	"GOPANEL_LOG_LEVEL", "GOPANEL_LOG_FILE_LEVEL", "GOPANEL_LOG_OUTPUT", "GOPANEL_LOG_DIR",
	// 安装统计：统计端端口 / 数据共享 / 上报地址 / 展示仓库
	EnvStatisticsPort, EnvStatisticsShare, EnvStatisticsRemoteURL,
	EnvStatisticsCNBRepo, EnvStatisticsGitHubRepo,
	// 容器引擎默认端点（KV 未设置时生效）
	"GOPANEL_CONTAINER_ENGINE_TYPE", "GOPANEL_CONTAINER_ENGINE_ENDPOINT",
	// 二进制应用 GitHub 加速（KV 未设置时生效）
	"GOPANEL_GITHUB_ACCEL_ENABLED", "GOPANEL_GITHUB_ACCEL_MIRROR_API_URL", "GOPANEL_GITHUB_ACCEL_MIRRORS",
	"GOPANEL_GITHUB_ACCEL_PROBE_INTERVAL_MINUTES", "GOPANEL_GITHUB_ACCEL_DOWNLOAD_TIMEOUT_SECONDS",
	"GOPANEL_GITHUB_ACCEL_RACE_DOWNLOAD",
}

// init 把连接池 / 重试变量并入启动自检清单：
// 这些变量此前只在 store 层读取、不在自检输出里，排障时看不到「到底传进来没有」。
func init() {
	seen := make(map[string]bool, len(EnvKeys))
	for _, key := range EnvKeys {
		seen[key] = true
	}
	for _, key := range AllPoolEnvKeys() {
		if !seen[key] {
			EnvKeys = append(EnvKeys, key)
			seen[key] = true
		}
	}
}

// secretEnvKeys 需要脱敏的环境变量（日志只输出是否设置 + 长度）
var secretEnvKeys = map[string]bool{
	"GOPANEL_DB_PASSWORD": true,
}

// EnvVar 启动自检用：单个环境变量的展示信息。
type EnvVar struct {
	// Key 变量名
	Key string
	// Value 展示值（敏感变量已脱敏）
	Value string
	// Set 是否已设置
	Set bool
}

// EnvSnapshot 采集启动自检列表中的环境变量（敏感值脱敏）。
func EnvSnapshot() []EnvVar {
	out := make([]EnvVar, 0, len(EnvKeys))
	for _, key := range EnvKeys {
		raw := strings.TrimSpace(os.Getenv(key))
		item := EnvVar{Key: key, Set: strings.Compare(raw, "") != 0}
		switch {
		case !item.Set:
			item.Value = "(unset)"
		case secretEnvKeys[key]:
			item.Value = MaskSecret(raw)
		default:
			item.Value = raw
		}
		out = append(out, item)
	}
	return out
}
