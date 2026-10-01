// env.go 日志模块环境变量名称（唯一事实来源）。
//
// 命名规则：GOPANEL_ 前缀 + 大写蛇形，与内部 config 包的约定保持一致。
// 历史名 GOPANEL_LOG_DIR 与配置键名 GOPANEL_LOG_DIR 同名，故无需别名映射：
// logger.Init 直接读取该变量（早于配置文件加载，属于「启动最早期」日志开关）。
package logger

const (
	// EnvLogLevel 终端日志级别 debug / info / warn / error，默认 info
	EnvLogLevel = `GOPANEL_LOG_LEVEL`
	// EnvLogFileLevel 文件日志级别 debug / info / warn / error，默认 debug。
	// 文件独立于终端级别：默认比终端更详尽（debug），便于事后追溯完整问题现场。
	EnvLogFileLevel = `GOPANEL_LOG_FILE_LEVEL`
	// EnvLogOutput 日志输出目标 console / file / console,file（all）
	EnvLogOutput = `GOPANEL_LOG_OUTPUT`
	// EnvLogDir 日志文件目录，默认 /var/log/gopanel（不可写回退 data/logs）
	EnvLogDir = `GOPANEL_LOG_DIR`
)
