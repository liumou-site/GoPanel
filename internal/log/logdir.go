// logdir.go 日志目录与单文件上限的解析、缓存与运行时设置。
//
// 目录解析优先级（高 → 低）：SetLogDir 显式值（配置文件 [log].dir）>
// 环境变量 GOPANEL_LOG_DIR > /var/log/gopanel（不可写回退 data/logs）。
// 探测结果按缓存返回，配置变化后经 invalidateLogDir 失效重探。
package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// defaultLogDir 宿主机默认日志目录（标准系统日志位置）
	defaultLogDir = `/var/log/gopanel`
	// fallbackLogDir 默认目录不可写时的回退目录（相对工作目录，开发态 / 非 root）
	fallbackLogDir = `data/logs`
	// defaultLogFile 主日志文件名
	defaultLogFile = `gopanel.log`
	// defaultFileMaxSizeMB 单日志文件默认上限（MB），可经配置文件 [log].max_size_mb 修改
	defaultFileMaxSizeMB = 20
)

var (
	// fileMaxSize 单日志文件上限（字节），默认 20MB；配置文件 [log].max_size_mb 可改
	fileMaxSize int64 = defaultFileMaxSizeMB << 20
	// explicitLogDir 显式指定的日志目录（SetLogDir，配置文件加载后设置；空=自动探测）
	explicitLogDir string
	// resolvedLogDir 已解析的日志目录缓存（logDir 首次调用时探测）
	resolvedLogDir string
)

// logDirMu 保护 resolvedLogDir 的「失效 - 重新探测」。
// 不能用 sync.Once：配置文件加载后 SetLogDir/Reload 需要重探目录，
// Once 无法重置会导致 logDir 永远返回旧值（甚至 Reload 清空缓存后返回空串，
// 日志被错落到进程工作目录）。
var logDirMu sync.Mutex

// logDir 日志目录解析（带缓存，失效后自动重新探测）：
// SetLogDir 显式值 > 环境变量 GOPANEL_LOG_DIR > /var/log/gopanel（不可写回退 data/logs）。
// 目标目录创建失败时回退 fallbackLogDir，保证日志始终有落点。
func logDir() string {
	logDirMu.Lock()
	defer logDirMu.Unlock()
	if strings.Compare(resolvedLogDir, ``) == 0 {
		resolvedLogDir = resolveLogDir()
	}
	return resolvedLogDir
}

// invalidateLogDir 使目录缓存失效：下次 logDir 调用按最新显式值 / 环境变量重新探测。
func invalidateLogDir() {
	logDirMu.Lock()
	resolvedLogDir = ``
	logDirMu.Unlock()
}

func resolveLogDir() string {
	candidates := []string{}
	if strings.Compare(explicitLogDir, ``) != 0 {
		candidates = append(candidates, explicitLogDir)
	}
	if dir := os.Getenv(EnvLogDir); strings.Compare(dir, ``) != 0 {
		candidates = append(candidates, dir)
	}
	candidates = append(candidates, defaultLogDir)
	for _, dir := range candidates {
		// #nosec G703 -- 路径来自固定候选目录清单（配置项 / /var/log/gopanel / data/logs）
		if err := os.MkdirAll(dir, 0o750); err == nil {
			return dir
		}
		fmt.Fprintln(os.Stderr, `logger: 日志目录 `+dir+` 不可用，尝试下一候选`)
	}
	fmt.Fprintln(os.Stderr, `logger: 全部日志目录候选不可用，回退 `+fallbackLogDir)
	_ = os.MkdirAll(fallbackLogDir, 0o750)
	return fallbackLogDir
}

// logFilePath 日志文件完整路径
func logFilePath() string {
	return filepath.Join(logDir(), defaultLogFile)
}

// SetLogDir 显式设置日志目录（配置文件 [log].dir；空串恢复自动探测）。
// 仅设置值，目录与专用日志的重建由 Reload 完成。
func SetLogDir(dir string) {
	explicitLogDir = strings.TrimSpace(dir)
	invalidateLogDir()
}

// Dir 当前日志目录（探测 / 配置后的最终值，自检输出与测试用）
func Dir() string { return logDir() }

// SetFileMaxSizeMB 设置单日志文件上限（MB，<=0 忽略）。对之后打开的文件目标生效，
// 已打开目标与主日志的重建由 Reload 完成。
func SetFileMaxSizeMB(mb int) {
	if mb <= 0 {
		return
	}
	fileMaxSize = int64(mb) << 20
}

// FileMaxSizeMB 当前单日志文件上限（MB）
func FileMaxSizeMB() int { return int(fileMaxSize >> 20) }

// Level 当前终端日志级别文本（系统设置「运行日志」页展示用）。
func Level() string { return level.String() }

// FileLevel 当前文件日志级别文本（落盘口径，通常比终端更详尽）。
func FileLevel() string { return fileLevel.String() }
