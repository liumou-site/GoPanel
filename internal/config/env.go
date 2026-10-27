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
	// EnvServerPort server.port 的自动映射名（GOPANEL_PORT 为其兼容别名）
	EnvServerPort = "GOPANEL_SERVER_PORT"
	// EnvPort server.port 的历史别名（文档 / 镜像 / 编排长期使用）
	EnvPort = "GOPANEL_PORT"
	// EnvSysEnv sys.env 的自动映射名（GOPANEL_ENV 为其兼容别名）
	EnvSysEnv = "GOPANEL_SYS_ENV"
	// EnvSysEnvAlias sys.env 的历史别名（运行模式 prod / dev）
	EnvSysEnvAlias = "GOPANEL_ENV"

	// EnvBaseURL server.site_url 的显式别名（面板对外访问地址，域名 / 反代部署）
	// 与命令行 `-se=URL` / GOPANEL_ENTRY 同源：都表示「站点地址前缀」，
	// 安装完成后打印访问地址时优先使用它（网卡 IP 拼出的地址在该场景不通）。
	EnvBaseURL = "GOPANEL_BASE_URL"
	// EnvDBName db.database 的历史别名（文档 / 编排 / 1Panel 模板长期使用）
	EnvDBName = "GOPANEL_DB_NAME"
	// EnvDBDatabase db.database 的自动映射名
	EnvDBDatabase = "GOPANEL_DB_DATABASE"
	// EnvDBPathBare 裸名兼容（1Panel 等平台直填 DB_PATH）
	EnvDBPathBare = "DB_PATH"
	// EnvDBPort db.port（host 未携带端口时按类型补默认端口）
	EnvDBPort = "GOPANEL_DB_PORT"
	// EnvDBDebug db.debug 的自动映射名（同时兼容裸名 DB_DEBUG）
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

	// EnvStatisticsEnabled statistics.enabled 的显式接线名
	// （置 true/1 时本进程即统计端：提供公共统计页与上报接口）
	EnvStatisticsEnabled = "GOPANEL_STATISTICS_ENABLED"
	// EnvStatisticsPort statistics.port 的显式接线名（统计端监听端口，默认 12396）
	EnvStatisticsPort = "GOPANEL_STATISTICS_PORT"
	// EnvStatisticsShare statistics.share 的显式接线名
	// （数据共享总开关，默认开启；置 false/0/off 后主程序不再上报）
	EnvStatisticsShare = "GOPANEL_STATISTICS_SHARE"
	// EnvStatisticsRemoteURL statistics.remote_url 的显式接线名
	// （上报目标统计端地址，默认官方 https://statistics.gopanel.liumou.site）
	EnvStatisticsRemoteURL = "GOPANEL_STATISTICS_REMOTE_URL"
)

// 环境变量别名在 applyEnvOverrides 中接线：applyEnvAliases 的键名写入顺序
// 决定最终优先级，故此处刻意只做声明，不在此处读取。
var _ = []string{
	EnvServerPort, EnvSysEnv, EnvSysEnvAlias, EnvBaseURL,
	EnvDBName, EnvDBDatabase, EnvDBPathBare, EnvDBPort, EnvDBDebug,
	EnvDBMaxIdle, EnvDBMaxOpen, EnvDBConnectTimeout, EnvDBRetry, EnvDBRetryInterval,
}

// ---------- 裸名（不加 GOPANEL_ 前缀）----------
//
// 1Panel / docker-compose 变量文件长期使用 DB_TYPE / DB_HOST / DB_PORT 这类裸名，
// 编排里也按「GOPANEL_DB_TYPE=${DB_TYPE:-postgres}」成对转发。
// 读取侧必须成对兼容：只认带前缀的名字，会让「变量面板里填了、代码没接」静默失效
// （Issue #113 的现象）。接线契约由 config_env_test.go 覆盖。
const (
	// EnvDBTypeBare db.type 裸名
	EnvDBTypeBare = "DB_TYPE"
	// EnvDBHostBare db.host 裸名
	EnvDBHostBare = "DB_HOST"
	// EnvDBPortBare db.port 裸名
	EnvDBPortBare = "DB_PORT"
	// EnvDBUserBare db.user 裸名
	EnvDBUserBare = "DB_USER"
	// EnvDBPasswordBare db.password 裸名
	EnvDBPasswordBare = "DB_PASSWORD"
	// EnvDBNameBare db.database 裸名（等价 DB_DATABASE）
	EnvDBNameBare = "DB_NAME"
	// EnvDBDatabaseBare db.database 裸名别名
	EnvDBDatabaseBare = "DB_DATABASE"
	// EnvDBFileBare db.file 裸名
	EnvDBFileBare = "DB_FILE"
	// EnvDBPrefixBare db.prefix 裸名
	EnvDBPrefixBare = "DB_PREFIX"
	// EnvDBCharsetBare db.options.charset 裸名
	EnvDBCharsetBare = "DB_CHARSET"
	// EnvDBDebugBare db.debug 裸名（与 EnvDBDebug 同值，保留语义化命名）
	EnvDBDebugBare = "DB_DEBUG"

	// EnvDBMaxIdleBare 连接池空闲连接数裸名
	EnvDBMaxIdleBare = "DB_MAX_IDLE"
	// EnvDBMaxOpenBare 连接池最大连接数裸名
	EnvDBMaxOpenBare = "DB_MAX_OPEN"
	// EnvDBConnectTimeoutBare 单次建连超时裸名
	EnvDBConnectTimeoutBare = "DB_CONNECT_TIMEOUT"
	// EnvDBRetryBare 建连失败重试次数裸名
	EnvDBRetryBare = "DB_RETRY"
	// EnvDBRetryIntervalBare 重试间隔裸名
	EnvDBRetryIntervalBare = "DB_RETRY_INTERVAL"
)

// FirstEnv 返回第一个非空环境变量取值（两侧空白已剔除），全部未设置时返回空串。
// 用于「GOPANEL_ 前缀优先、裸名兜底」的成对读取，保证文档与代码同一口径。
func FirstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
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
		if value == "" {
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
		if value == "" {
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

// PairEnvs 生成「带前缀 → 裸名」的候选变量序列（去重，保持顺序）。
// 接线表用它声明，避免各处手写两遍常量名而漏掉一侧。
func PairEnvs(prefixed string, bare ...string) []string {
	keys := make([]string, 0, 1+len(bare))
	keys = append(keys, prefixed)
	for _, key := range bare {
		if key != prefixed {
			keys = append(keys, key)
		}
	}
	return keys
}
