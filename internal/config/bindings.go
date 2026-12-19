// bindings.go 环境变量 → 配置键的显式接线表。
//
// 与 env.go 的分工：env.go 只做变量名声明（唯一事实来源），
// 本文件决定这些变量写到哪个配置键、以及同名键多候选时的优先级。
package config

import (
	"os"
	"strings"

	"github.com/spf13/viper"
)

// envBindings 环境变量 → 配置键接线表。
//
// 全部使用 GOPANEL_ 前缀 + TOML 键名大写（GOPANEL_DB_TYPE /
// GOPANEL_SERVER_PORT / ...），不存在历史别名或裸名兜底。
//
// 必须显式接线的原因：viper 的 AutomaticEnv 只在「配置里已存在同名键」时才生效，
// 无配置文件（环境变量驱动形态）时 GOPANEL_DB_TYPE、GOPANEL_SERVER_PORT 会被静默忽略——
// 这正是线上看到「环境变量已设置却报 不支持的数据库类型: ""」的根因。
var envBindings = []struct {
	// envs 候选环境变量名（按顺序取第一个非空值）
	envs []string
	// key 目标 viper 配置键（TOML 点分路径）
	key string
}{
	{[]string{EnvSysEnv}, "sys.env"},
	{[]string{EnvInstallDir}, "install_dir"},
	{[]string{EnvServerPort}, "server.port"},
	// 站点访问地址：域名 / 反代部署时安装完成后的打印地址取它，
	// 不再用「网卡 IP + 端口」硬凑（那种地址在反代场景一律不通）
	{[]string{EnvBaseURL}, "server.site_url"},
	// 面板 HTTPS 直出与会话 Cookie 安全开关（默认开启；显式 false 才关闭）
	{[]string{EnvServerTLSEnable}, "server.tls_enable"},
	{[]string{EnvServerCookieSecure}, "server.cookie_secure"},
	{[]string{"GOPANEL_DB_TYPE"}, "db.type"},
	{[]string{"GOPANEL_DB_HOST"}, "db.host"},
	{[]string{"GOPANEL_DB_PORT"}, "db.port"},
	{[]string{"GOPANEL_DB_USER"}, "db.user"},
	{[]string{"GOPANEL_DB_PASSWORD"}, "db.password"},
	// db.database 的唯一来源；SQLite 时该值即数据文件路径。
	// 该条目只负责变量名登记（接线契约测试用），实际赋值见 applyDBDatabaseOverride。
	{[]string{EnvDBDatabase}, "db.database"},
	{[]string{"GOPANEL_DB_PREFIX"}, "db.prefix"},
	{[]string{"GOPANEL_DB_DEBUG"}, "db.debug"},
	{[]string{"GOPANEL_DB_CHARSET"}, "db.options.charset"},
	{[]string{"GOPANEL_LOG_LEVEL"}, "log.level"},
	{[]string{"GOPANEL_LOG_FILE_LEVEL"}, "log.file_level"},
	{[]string{"GOPANEL_LOG_OUTPUT"}, "log.output"},
	{[]string{"GOPANEL_LOG_DIR"}, "log.dir"},
	// 主机终端白名单（逗号分隔多值，viper 解码时按逗号切分为数组）与
	// 文件管理根目录；两个键都只能在 shell 侧设置，网页端无修改入口
	{[]string{"GOPANEL_TERMINAL_ALLOW_IPS"}, "terminal.allow_ips"},
	// 宿主机桌面转发（[desktop] 段）：准入仍复用终端白名单，
	// 这里只接线转发目标与采集开关
	{[]string{"GOPANEL_DESKTOP_ENABLED"}, "desktop.enabled"},
	{[]string{"GOPANEL_DESKTOP_AUTO_START_VNC"}, "desktop.auto_start_vnc"},
	{[]string{"GOPANEL_DESKTOP_DISPLAY"}, "desktop.display"},
	{[]string{"GOPANEL_DESKTOP_VNC_ADDR"}, "desktop.vnc_addr"},
	// guacd 视角的采集地址（guacd 与面板不在同一网络命名空间时必填）
	{[]string{"GOPANEL_DESKTOP_VNC_ADDR_FOR_GUACD"}, "desktop.vnc_addr_for_guacd"},
	{[]string{"GOPANEL_DESKTOP_VNC_PASSWORD"}, "desktop.vnc_password"},
	{[]string{"GOPANEL_DESKTOP_GUACD_ADDR"}, "desktop.guacd_addr"},
	{[]string{"GOPANEL_FILE_MANAGER_ROOT"}, "filemanager.root"},
	// 服务端路径围栏的追加白名单（逗号分隔多值，与终端白名单同口径）
	{[]string{"GOPANEL_PATHGUARD_DIRS"}, "pathguard.dirs"},
	// 堡垒机功能开关（[bastion].enabled，默认关闭，仅 shell 级配置可改）
	{[]string{EnvBastionEnabled}, "bastion.enabled"},
	// 后台任务日志文件保留份数（[task].max_log_files）
	{[]string{EnvTaskMaxLogFiles}, "task.max_log_files"},
	// 安装统计（[statistics] 段）：统计端端口 / 数据共享开关 / 上报地址
	{[]string{EnvStatisticsPort}, "statistics.port"},
	{[]string{EnvStatisticsShare}, "statistics.share"},
	{[]string{EnvStatisticsRemoteURL}, "statistics.remote_url"},
	{[]string{EnvStatisticsCNBRepo}, "statistics.cnb_repo"},
	{[]string{EnvStatisticsGitHubRepo}, "statistics.github_repo"},
	// 容器引擎默认端点（只作 KV 未设置时的默认值，DOCKER_HOST 仍由客户端读取）
	{[]string{"GOPANEL_CONTAINER_ENGINE_TYPE"}, "container_engine.type"},
	{[]string{"GOPANEL_CONTAINER_ENGINE_ENDPOINT"}, "container_engine.endpoint"},
	// 二进制应用 GitHub 加速（只作 KV 未设置时的默认值）
	{[]string{"GOPANEL_GITHUB_ACCEL_ENABLED"}, "github_accel.enabled"},
	{[]string{"GOPANEL_GITHUB_ACCEL_MIRROR_API_URL"}, "github_accel.mirror_api_url"},
	{[]string{"GOPANEL_GITHUB_ACCEL_MIRRORS"}, "github_accel.mirrors"},
	{[]string{"GOPANEL_GITHUB_ACCEL_PROBE_INTERVAL_MINUTES"}, "github_accel.probe_interval_minutes"},
	{[]string{"GOPANEL_GITHUB_ACCEL_DOWNLOAD_TIMEOUT_SECONDS"}, "github_accel.download_timeout_seconds"},
	{[]string{"GOPANEL_GITHUB_ACCEL_RACE_DOWNLOAD"}, "github_accel.race_download"},
}

// PoolEnvKeys 连接池与建连重试参数（store 层读取，全部 GOPANEL_ 前缀）。
// 归拢在此处是为了让「文档声明的键」与「代码读取的键」有唯一对照表，
// 避免再次出现单侧接线导致的静默失效。
var PoolEnvKeys = struct {
	// MaxIdle 连接池空闲连接数候选变量
	MaxIdle []string
	// MaxOpen 连接池最大连接数候选变量
	MaxOpen []string
	// ConnectTimeout 单次建连超时候选变量
	ConnectTimeout []string
	// Retry 建连失败重试次数候选变量
	Retry []string
	// RetryInterval 重试间隔候选变量
	RetryInterval []string
}{
	MaxIdle:        []string{EnvDBMaxIdle},
	MaxOpen:        []string{EnvDBMaxOpen},
	ConnectTimeout: []string{EnvDBConnectTimeout},
	Retry:          []string{EnvDBRetry},
	RetryInterval:  []string{EnvDBRetryInterval},
}

// AllPoolEnvKeys 展开 PoolEnvKeys 的全部候选变量名（供启动自检与接线校验使用）
func AllPoolEnvKeys() []string {
	out := make([]string, 0, 10)
	for _, keys := range [][]string{
		PoolEnvKeys.MaxIdle, PoolEnvKeys.MaxOpen, PoolEnvKeys.ConnectTimeout,
		PoolEnvKeys.Retry, PoolEnvKeys.RetryInterval,
	} {
		out = append(out, keys...)
	}
	return out
}

// applyEnvOverrides 按接线表把环境变量写入 viper（显式 Set，优先级高于配置文件）。
// 同一配置键存在多个候选变量时取第一个非空值；已设置的值不再被后续候选覆盖，
// 因此 GOPANEL_ 组在前、通用 DB_ 组在后即可实现「GOPANEL_ 优先」。
//
// db.database 不在主循环里赋值：需要先确定数据库类型，再按统一口径处理。
func applyEnvOverrides(v *viper.Viper) {
	assigned := make(map[string]bool, len(envBindings))
	for _, b := range envBindings {
		if strings.Compare(b.key, "db.database") == 0 || assigned[b.key] {
			continue
		}
		for _, env := range b.envs {
			value := strings.TrimSpace(os.Getenv(env))
			if strings.Compare(value, "") == 0 {
				continue
			}
			v.Set(b.key, value)
			assigned[b.key] = true
			break
		}
	}
	applyDBDatabaseOverride(v)
}

// applyDBDatabaseOverride 把唯一环境变量 GOPANEL_DB_DATABASE 写到 db.database，
// 在环境变量主循环之后执行（此时 db.type 已由主循环与配置文件确定）。
// SQLite 形态下该值就是数据文件路径；MySQL/PostgreSQL 形态下是库名。
func applyDBDatabaseOverride(v *viper.Viper) {
	if value := strings.TrimSpace(os.Getenv(EnvDBDatabase)); strings.Compare(value, "") != 0 {
		v.Set("db.database", value)
	}
}
