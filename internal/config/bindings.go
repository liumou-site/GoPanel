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
// 分两组，GOPANEL_ 前缀优先（同时设置时以 GOPANEL_ 为准）：
//   - GOPANEL_*：推荐写法（GOPANEL_DB_TYPE / GOPANEL_PORT / ...）
//   - DB_*：1Panel 等平台变量文件的历史写法（DB_TYPE / DB_HOST / DB_NAME / ...）
//
// 必须显式接线的原因：viper 的 AutomaticEnv 只在「配置里已存在同名键」时才生效，
// 无配置文件（环境变量驱动形态）时 GOPANEL_DB_TYPE、GOPANEL_PORT 会被静默忽略——
// 这正是线上看到「DB_TYPE=postgres 已设置却报 不支持的数据库类型: ""」的根因。
var envBindings = []struct {
	// envs 候选环境变量名（按顺序取第一个非空值）
	envs []string
	// key 目标 viper 配置键（TOML 点分路径）
	key string
}{
	// GOPANEL_SERVER_PORT / GOPANEL_SYS_ENV 为 viper 自动映射名，
	// GOPANEL_PORT / GOPANEL_ENV 为文档与编排长期使用的别名；别名优先
	{[]string{EnvSysEnvAlias, EnvSysEnv}, "sys.env"},
	{[]string{EnvPort, EnvServerPort}, "server.port"},
	// 站点访问地址：域名 / 反代部署时安装完成后的打印地址取它，
	// 不再用「网卡 IP + 端口」硬凑（那种地址在反代场景一律不通）
	{[]string{EnvBaseURL}, "server.site_url"},
	{[]string{"GOPANEL_DB_TYPE"}, "db.type"},
	{[]string{"GOPANEL_DB_HOST"}, "db.host"},
	{[]string{"GOPANEL_DB_PORT"}, "db.port"},
	{[]string{"GOPANEL_DB_USER", "GOPANEL_DB_USERNAME"}, "db.user"},
	{[]string{"GOPANEL_DB_PASSWORD", "GOPANEL_DB_PASS"}, "db.password"},
	// db.database 的候选变量按数据库类型决定（DB_PATH 仅 sqlite 有效）：
	// 以下条目只负责变量名登记（接线契约测试用），实际赋值见 applyDBDatabaseOverride
	// （sqlite 形态下 GOPANEL_DB_PATH 语义更准确，故优先于 GOPANEL_DB_NAME）
	{[]string{EnvDBPath}, "db.database"},
	{[]string{"GOPANEL_DB_NAME", "GOPANEL_DB_DATABASE"}, "db.database"},
	{[]string{"GOPANEL_DB_FILE"}, "db.file"},
	{[]string{"GOPANEL_DB_PREFIX"}, "db.prefix"},
	{[]string{"GOPANEL_DB_DEBUG"}, "db.debug"},
	{[]string{"GOPANEL_DB_CHARSET"}, "db.options.charset"},
	{PairEnvs(EnvDBTypeBare), "db.type"},
	{PairEnvs(EnvDBHostBare), "db.host"},
	{PairEnvs(EnvDBPortBare), "db.port"},
	{[]string{EnvDBUserBare, "DB_USERNAME"}, "db.user"},
	{PairEnvs(EnvDBPasswordBare, "DB_PASS"), "db.password"},
	{[]string{EnvDBNameBare, EnvDBDatabaseBare}, "db.database"},
	{[]string{EnvDBPathBare}, "db.database"},
	{PairEnvs(EnvDBFileBare), "db.file"},
	{PairEnvs(EnvDBPrefixBare), "db.prefix"},
	{PairEnvs(EnvDBDebugBare), "db.debug"},
	{PairEnvs(EnvDBCharsetBare), "db.options.charset"},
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
	// guacd 视角的采集地址（容器化 guacd 与宿主不在同一 netns 时必填）
	{[]string{"GOPANEL_DESKTOP_VNC_ADDR_FOR_GUACD"}, "desktop.vnc_addr_for_guacd"},
	{[]string{"GOPANEL_DESKTOP_VNC_PASSWORD"}, "desktop.vnc_password"},
	{[]string{"GOPANEL_DESKTOP_GUACD_ADDR"}, "desktop.guacd_addr"},
	{[]string{"GOPANEL_FILE_MANAGER_ROOT", "GOPANEL_FILEMANAGER_ROOT"}, "filemanager.root"},
	// 服务端路径围栏的追加白名单（逗号分隔多值，与终端白名单同口径）
	{[]string{"GOPANEL_PATHGUARD_DIRS"}, "pathguard.dirs"},
	// 后台任务日志文件保留份数（[task].max_log_files）
	{[]string{EnvTaskMaxLogFiles}, "task.max_log_files"},
	// 安装统计（[statistics] 段）：统计端启用开关 / 端口 / 数据共享开关 / 上报地址
	{[]string{EnvStatisticsEnabled}, "statistics.enabled"},
	{[]string{EnvStatisticsPort}, "statistics.port"},
	{[]string{EnvStatisticsShare}, "statistics.share"},
	{[]string{EnvStatisticsRemoteURL}, "statistics.remote_url"},
}

// PoolEnvKeys 连接池与建连重试参数（store 层读取，GOPANEL_ 前缀与裸名成对）。
// 归拢在此处是为了让「编排声明的键」与「代码读取的键」有唯一对照表，
// 由 deploy_contract_test.go 自动校验，避免再次出现单侧接线导致的静默失效。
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
	MaxIdle:        PairEnvs(EnvDBMaxIdle, EnvDBMaxIdleBare),
	MaxOpen:        PairEnvs(EnvDBMaxOpen, EnvDBMaxOpenBare),
	ConnectTimeout: PairEnvs(EnvDBConnectTimeout, EnvDBConnectTimeoutBare),
	Retry:          PairEnvs(EnvDBRetry, EnvDBRetryBare),
	RetryInterval:  PairEnvs(EnvDBRetryInterval, EnvDBRetryIntervalBare),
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
// db.database 不在主循环里赋值：它的候选变量与数据库类型相关（DB_PATH 仅 sqlite
// 有效），改由类型确定后的 applyDBDatabaseOverride 统一处理。
func applyEnvOverrides(v *viper.Viper) {
	assigned := make(map[string]bool, len(envBindings))
	for _, b := range envBindings {
		if b.key == "db.database" || assigned[b.key] {
			continue
		}
		for _, env := range b.envs {
			value := strings.TrimSpace(os.Getenv(env))
			if value == "" {
				continue
			}
			v.Set(b.key, value)
			assigned[b.key] = true
			break
		}
	}
	applyDBDatabaseOverride(v)
}

// applyDBDatabaseOverride 按生效的数据库类型决定 db.database 的候选变量，
// 在环境变量主循环之后执行（此时 db.type 已由主循环与配置文件确定）。
//
// 候选规则：
//   - sqlite：GOPANEL_DB_PATH / DB_PATH 是数据文件路径，语义最准确，优先于库名；
//   - mysql / postgres：DB_PATH 不参与（那是 SQLite 专用字段），库名只取
//     GOPANEL_DB_NAME / GOPANEL_DB_DATABASE / DB_NAME / DB_DATABASE。
//
// 背景：早期 1Panel 编排曾把 DB_PATH=/home/gopanel/config/gopanel.db 无条件转发进容器，
// 旧实现把它无条件绑到 db.database，导致 postgres 部署把 sqlite 文件路径当成库名，
// 出现 database=/home/gopanel/config/gopanel.db 与 no such host 一类的连接失败。
func applyDBDatabaseOverride(v *viper.Viper) {
	candidates := []string{
		EnvDBName, EnvDBDatabase,
		EnvDBNameBare, EnvDBDatabaseBare,
	}
	if normalizedDBType(v) == DriverSQLite {
		// SQLite：路径优先（GOPANEL_DB_PATH > 库名 > DB_PATH），保持历史编排行为
		candidates = []string{
			EnvDBPath, EnvDBName, EnvDBDatabase,
			EnvDBNameBare, EnvDBDatabaseBare, EnvDBPathBare,
		}
	}
	for _, env := range candidates {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			v.Set("db.database", value)
			return
		}
	}
}

// normalizedDBType 返回当前生效的数据库类型（已归一化）。
// 优先级：主循环写入的环境变量 db.type > 配置文件 db.type > 内置默认类型；
// 类型非法时回退默认类型，具体校验交给 Validate 在 Unmarshal 后统一报错。
func normalizedDBType(v *viper.Viper) string {
	if t := strings.TrimSpace(v.GetString("db.type")); t != "" {
		if n, err := NormalizeDBType(t); err == nil {
			return n
		}
	}
	return DefaultDBType
}
