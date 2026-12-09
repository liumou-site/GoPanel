// Package logger 基于 zap 的全局结构化日志。
// 控制台与文件双输出、统一 JSON 编码，取代 admpub/log 成为应用日志的唯一出口；
// webcore 体系内部的 admpub/log 输出由 application 包中的桥接转发到这里。
//
//	环境变量（与启动参数体系一致，GOPANEL_LOG_LEVEL/GOPANEL_LOG_OUTPUT 同时也是配置键）：
//
//	GOPANEL_LOG_LEVEL      终端级别 debug / info / warn / error，默认 info
//	GOPANEL_LOG_FILE_LEVEL 文件级别 debug / info / warn / error，默认 debug（默认比终端更详尽）
//	GOPANEL_LOG_OUTPUT     console,file / console / file / all，默认 console,file
//	GOPANEL_LOG_DIR        日志文件目录，默认 /var/log/gopanel（不可写回退 data/logs）
//
// 级别按输出目标拆分：终端默认 info（少噪声、贴近 `docker logs`），
// 文件默认 debug（完整记录问题现场，便于事后追溯）。
// 默认「双输出」——容器里看 `docker logs`（stdout），同时落盘。
// 除环境变量外，输出目标与目录 / 单文件上限还可在配置文件加载后经
// ApplyConfig 重配（config.toml [log] 段，环境变量优先），由启动层调用。
package logger

import (
	"os"
	"strings"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Logger 全局日志实例（Init 之后可用，未初始化时各助手函数静默跳过）
var Logger *zap.Logger

// level 终端日志级别，Init 后可通过 SetLevel 动态调整。
// 与 fileLevel 相互独立：终端默认 info，文件默认 debug。
var level = zap.NewAtomicLevelAt(zap.InfoLevel)

// fileLevel 文件日志级别，Init 后可通过 SetFileLevel 动态调整。
// 默认 debug——文件落盘用于事后完整追溯，故比终端更详尽。
var fileLevel = zap.NewAtomicLevelAt(zap.DebugLevel)

// rotatingFile 主日志文件输出（供 Sync 落盘），未启用文件输出时为 nil。
// 文件日志目标按路径登记在 fileTargets，供 db-init.log 等专用日志复用，
// 避免同一文件被两个 logger 各自打开（会出现丢行与句柄失效）。
var (
	rotatingFile  *RotatingFileWriter
	fileTargets   = map[string]*fileWriterTarget{}
	fileTargetsMu sync.Mutex
	// lastMode 最近一次构建的输出模式（Reload 重建时复用）
	lastMode outputMode = outputBoth
)

// encoderConfig 日志 JSON 编码配置（控制台与文件输出共用）
var encoderConfig = zapcore.EncoderConfig{
	TimeKey:        `timestamp`,
	LevelKey:       `level`,
	NameKey:        `logger`,
	CallerKey:      `caller`,
	MessageKey:     `message`,
	StacktraceKey:  `stacktrace`,
	LineEnding:     zapcore.DefaultLineEnding,
	EncodeLevel:    zapcore.LowercaseLevelEncoder,
	EncodeTime:     zapcore.ISO8601TimeEncoder,
	EncodeDuration: zapcore.StringDurationEncoder,
	EncodeCaller:   zapcore.ShortCallerEncoder,
}

// Init 初始化全局日志。文件目标打开失败时仅保留控制台输出，不视为致命错误
// （例如工作目录只读），返回值始终为 nil 以便调用方忽略。
func Init() {
	lvl := zap.NewAtomicLevelAt(zap.InfoLevel)
	if v := os.Getenv(EnvLogLevel); strings.Compare(v, ``) != 0 {
		if err := lvl.UnmarshalText([]byte(v)); err != nil {
			// 无效取值时回退 info，并在 stderr 给出可见提示
			noteLogChainIssue(`无效的 ` + EnvLogLevel + ` 值 ` + v + `，回退为 info`)
		}
	}
	SetLevelAtomic(lvl)

	flvl := zap.NewAtomicLevelAt(zap.DebugLevel)
	if v := os.Getenv(EnvLogFileLevel); strings.Compare(v, ``) != 0 {
		if err := flvl.UnmarshalText([]byte(v)); err != nil {
			noteLogChainIssue(`无效的 ` + EnvLogFileLevel + ` 值 ` + v + `，回退为 debug`)
		}
	}
	fileLevel = flvl

	// 目录候选（显式值 / 环境变量）可能已变化：先失效缓存再重开专用日志，
	// 否则 Reset* 会按上一次的旧目录关闭目标
	invalidateLogDir()
	ResetDBInit()      // 同一进程重复 Init（测试/热路径）时清空 db-init.log，保持覆盖语义
	ResetUpgrade()     // upgrade.log 追加语义：仅丢弃旧句柄，重开时仍指向同路径新写入器
	ResetInstall()     // install.log 追加语义：同 upgrade.log
	ResetSSHGuardian() // ssh-guardian.log 追加语义：同 upgrade.log
	ResetService()     // service.log 追加语义：同 upgrade.log
	lastMode = parseOutput(os.Getenv(EnvLogOutput))
	activateLogger(newLogger(lastMode))
}

// SetOutput 按最终日志配置重建输出目标（console / file / all，见 parseOutput）。
// 供启动参数层在解析出「命令行 > 环境变量 > 配置文件 > 默认值」的结果后调用，
// 使命令行 -log-output 与配置文件中的日志配置同样生效；
// 传入空值时保持 Init 的结果不变。级别由各自独立的 AtomicLevel 提供，无需重建。
func SetOutput(mode string) {
	if strings.Compare(strings.TrimSpace(mode), ``) == 0 {
		return
	}
	lastMode = parseOutput(mode)
	activateLogger(newLogger(lastMode))
}

// Reload 按「当前输出模式 + 日志目录 + 文件上限」重建全部输出：
// 主日志重建、专用日志（db-init / upgrade / install / service）重开。配置文件加载后调用。
func Reload() {
	ResetDBInit()
	ResetUpgrade()
	ResetInstall()
	ResetSSHGuardian()
	ResetService()
	// 目录变化后主文件路径可能变化：先关旧目标再重建主 logger
	if rotatingFile != nil {
		closeFileWriterTarget(rotatingFile.Path())
		rotatingFile = nil
	}
	invalidateLogDir() // 重新探测目录（可能因 SetLogDir 变化）
	activateLogger(newLogger(lastMode))
}

// newLogger 按输出模式构建 logger；文件目标不可用时自动降级为控制台。
// 终端核心用 level（默认 info），文件核心用 fileLevel（默认 debug），两者互不影响。
func newLogger(mode outputMode) *zap.Logger {
	makeCore := func(ws zapcore.WriteSyncer, en zapcore.LevelEnabler) zapcore.Core {
		return zapcore.NewCore(zapcore.NewJSONEncoder(encoderConfig), ws, en)
	}
	var cores []zapcore.Core
	switch mode {
	case outputConsole:
		cores = append(cores, makeCore(zapcore.AddSync(os.Stdout), level))
	case outputFile:
		if core, ok := fileCore(makeCore); ok {
			cores = append(cores, core)
		} else {
			// 文件输出不可用（目录只读 / 属主不对 / 磁盘满）时不能变成
			// 零 core 的静默 logger：降级控制台，至少让容器日志还能看到
			// 「日志链路断了」以及后续启动结果。
			cores = append(cores, makeCore(zapcore.AddSync(os.Stdout), level))
		}
	default: // console,file
		cores = append(cores, makeCore(zapcore.AddSync(os.Stdout), level))
		if core, ok := fileCore(makeCore); ok {
			cores = append(cores, core)
		}
	}
	return zap.New(zapcore.NewTee(cores...),
		zap.AddCaller(),
		zap.AddCallerSkip(1), // 各助手函数比调用方多一层栈帧
		zap.AddStacktrace(zap.ErrorLevel),
	)
}

// fileCore 构建文件输出核心；目录或文件不可用时告警并放弃文件输出。
// 文件写入器统一经 lockedWriter 串行化：zap Core 自身不保证 Write 互斥，
// 并发写普通文件会出现互相覆盖（表现为日志丢行）。
func fileCore(makeCore func(zapcore.WriteSyncer, zapcore.LevelEnabler) zapcore.Core) (zapcore.Core, bool) {
	// 复用已打开的文件写入器：SetOutput 重建输出目标时不重复打开同一文件
	target := openFileWriterTarget(logFilePath())
	if target == nil {
		return nil, false
	}
	rotatingFile = target.writer
	return makeCore(target.WriteSyncer(), fileLevel), true
}

type outputMode int

const (
	outputBoth outputMode = iota
	outputConsole
	outputFile
)

// parseOutput 解析 EnvLogOutput：console(stdout)/file/all(console,file)/逗号组合
func parseOutput(v string) outputMode {
	v = strings.TrimSpace(strings.ToLower(v))
	if strings.Compare(v, ``) == 0 {
		return outputBoth
	}
	hasConsole, hasFile := false, false
	for _, part := range strings.Split(v, `,`) {
		switch strings.TrimSpace(part) {
		case `console`, `stdout`, `stderr`:
			hasConsole = true
		case `file`:
			hasFile = true
		case `all`, `both`:
			hasConsole, hasFile = true, true
		}
	}
	switch {
	case hasConsole && hasFile:
		return outputBoth
	case hasFile:
		return outputFile
	case hasConsole:
		return outputConsole
	default:
		return outputBoth
	}
}

// SetLevelAtomic 替换终端日志级别（供 Init 与动态调整使用）
func SetLevelAtomic(l zap.AtomicLevel) {
	level = l
}

// SetLevel 动态调整终端日志级别（debug/info/warn/error，无效取值忽略）。
// 只影响终端输出；文件级别见 SetFileLevel。
func SetLevel(l string) {
	if strings.Compare(l, ``) == 0 {
		return
	}
	if err := level.UnmarshalText([]byte(l)); err != nil {
		return
	}
}

// SetFileLevel 动态调整文件日志级别（debug/info/warn/error，无效取值忽略）。
// 只影响文件落盘；终端级别见 SetLevel。
func SetFileLevel(l string) {
	if strings.Compare(l, ``) == 0 {
		return
	}
	if err := fileLevel.UnmarshalText([]byte(l)); err != nil {
		return
	}
}
