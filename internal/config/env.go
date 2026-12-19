// env.go 环境变量名称清单（唯一事实来源）。
//
// 命名规则：GOPANEL_ + TOML 键名大写（`.` → `_`）由 viper 自动映射；
// 本文件只列出「需要显式接线或跨包引用」的变量，避免各文件硬编码字符串
// 导致文档、编排与代码三方漂移。
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// EnvServerPort server.port 的唯一环境变量名
	EnvServerPort = "GOPANEL_SERVER_PORT"
	// EnvInstallDir install_dir 的唯一环境变量名（应用安装目录，绝对路径）
	EnvInstallDir = "GOPANEL_INSTALL_DIR"
	// EnvSysEnv sys.env 的唯一环境变量名（运行模式 prod / dev）
	EnvSysEnv = "GOPANEL_SYS_ENV"

	// EnvServerTLSEnable server.tls_enable 的自动映射名
	// （面板端口 HTTPS 直出开关，默认开启；显式 false 才回 HTTP）
	EnvServerTLSEnable = "GOPANEL_SERVER_TLS_ENABLE"
	// EnvServerCookieSecure server.cookie_secure 的自动映射名
	// （HTTPS 下会话 Cookie 仅经加密通道传输，默认开启）
	EnvServerCookieSecure = "GOPANEL_SERVER_COOKIE_SECURE"

	// EnvBaseURL server.site_url 的显式别名（面板对外访问地址，域名 / 反代部署）
	// 与命令行 `-se=URL` / GOPANEL_ENTRY 同源：都表示「站点地址前缀」，
	// 安装完成后打印访问地址时优先使用它（网卡 IP 拼出的地址在该场景不通）。
	EnvBaseURL = "GOPANEL_BASE_URL"
	// EnvDBDatabase db.database 的唯一环境变量名（SQLite 时即数据文件路径）
	EnvDBDatabase = "GOPANEL_DB_DATABASE"
	// EnvDBPort db.port（host 未携带端口时按类型补默认端口）
	EnvDBPort = "GOPANEL_DB_PORT"
	// EnvDBDebug db.debug 的自动映射名
	EnvDBDebug = "GOPANEL_DB_DEBUG"

	// EnvDBMaxIdle 连接池空闲连接数
	EnvDBMaxIdle = "GOPANEL_DB_MAX_IDLE"
	// EnvDBMaxOpen 连接池最大连接数
	EnvDBMaxOpen = "GOPANEL_DB_MAX_OPEN"
	// EnvDBConnectTimeout 单次建连超时（如 10s）
	EnvDBConnectTimeout = "GOPANEL_DB_CONNECT_TIMEOUT"
	// EnvDBRetry 建连失败重试次数（仅针对连接错误）
	EnvDBRetry = "GOPANEL_DB_RETRY"
	// EnvDBRetryInterval 重试间隔（如 3s）
	EnvDBRetryInterval = "GOPANEL_DB_RETRY_INTERVAL"

	// EnvTaskMaxLogFiles task.max_log_files 的显式接线名
	// （后台任务日志文件保留份数，默认 200，超出删最旧一份完成轮转）
	EnvTaskMaxLogFiles = "GOPANEL_TASK_MAX_LOG_FILES"

	// EnvStatisticsPort statistics.port 的显式接线名（统计端监听端口，默认 12396）
	// 仅统计端独立入口（cmd/statistics）使用；面板不监听该端口。
	EnvStatisticsPort = "GOPANEL_STATISTICS_PORT"
	// EnvStatisticsShare statistics.share 的显式接线名
	// （数据共享总开关，默认开启；置 false/0/off 后主程序不再上报）
	EnvStatisticsShare = "GOPANEL_STATISTICS_SHARE"
	// EnvBastionEnabled bastion.enabled 的显式接线名（堡垒机功能开关，默认关闭；
	// 与配置文件同属 shell 级配置，网页端无修改入口）
	EnvBastionEnabled = "GOPANEL_BASTION_ENABLED"
	// EnvStatisticsRemoteURL statistics.remote_url 的显式接线名
	// （上报目标统计端地址，默认官方 https://statistics.gopanel.liumou.site）
	EnvStatisticsRemoteURL = "GOPANEL_STATISTICS_REMOTE_URL"
	// EnvStatisticsCNBRepo statistics.cnb_repo 的显式接线名（统计端展示的 CNB 仓库）
	EnvStatisticsCNBRepo = "GOPANEL_STATISTICS_CNB_REPO"
	// EnvStatisticsGitHubRepo statistics.github_repo 的显式接线名（统计端展示的 GitHub 仓库）
	EnvStatisticsGitHubRepo = "GOPANEL_STATISTICS_GITHUB_REPO"
)

// 环境变量别名在 applyEnvOverrides 中接线：applyEnvAliases 的键名写入顺序
// 决定最终优先级，故此处刻意只做声明，不在此处读取。
var _ = []string{
	EnvServerPort, EnvInstallDir, EnvSysEnv, EnvBaseURL,
	EnvServerTLSEnable, EnvServerCookieSecure,
	EnvDBDatabase, EnvDBPort, EnvDBDebug,
	EnvDBMaxIdle, EnvDBMaxOpen, EnvDBConnectTimeout, EnvDBRetry, EnvDBRetryInterval,
	EnvBastionEnabled,
	EnvStatisticsPort, EnvStatisticsShare, EnvStatisticsRemoteURL,
	EnvStatisticsCNBRepo, EnvStatisticsGitHubRepo,
}

// FirstEnv 按候选顺序返回第一个非空环境变量取值（两侧空白已剔除），
// 全部未设置时返回空串。当前调用方均为同一配置键的 GOPANEL_ 候选。
func FirstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); strings.Compare(value, "") != 0 {
			return value
		}
	}
	return ""
}

// FirstEnvInt 返回第一个可解析为正整数的环境变量取值。
// 非法值（非数字 / 非正数）跳过继续尝试下一个候选，最终都没有时 ok=false。
func FirstEnvInt(keys ...string) (int, bool) {
	for _, key := range keys {
		value := strings.TrimSpace(os.Getenv(key))
		if strings.Compare(value, "") == 0 {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			continue
		}
		return n, true
	}
	return 0, false
}

// FirstEnvDuration 返回第一个可解析为时长的环境变量取值（如 3s / 500ms）。
func FirstEnvDuration(keys ...string) (time.Duration, bool) {
	for _, key := range keys {
		value := strings.TrimSpace(os.Getenv(key))
		if strings.Compare(value, "") == 0 {
			continue
		}
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			continue
		}
		return d, true
	}
	return 0, false
}
