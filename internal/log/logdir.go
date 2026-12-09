// logdir.go 日志目录与单文件上限的解析、缓存与运行时设置。
//
// 目录解析优先级（高 → 低）：SetLogDir 显式值（配置文件 [log].dir）>
// 环境变量 GOPANEL_LOG_DIR > /var/log/gopanel（不可写回退 data/logs）。
// 探测结果按缓存返回，配置变化后经 invalidateLogDir 失效重探。
package logger

import (
	"errors"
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
	// tempLogDirName 容器里 /app/logs 与 /app/data 都是 root 属主挂载时，最后可写的临时目录
	tempLogDirName = `gopanel-logs`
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
// SetLogDir 显式值 > 环境变量 GOPANEL_LOG_DIR > /var/log/gopanel（不可写回退 data/logs；
// 仍不可写时落到系统临时目录 gopanel-logs，保证容器里至少还有文件日志）。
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
		if err := ensureWritableLogDir(dir); err == nil {
			return dir
		} else {
			noteLogChainIssue(`日志目录 ` + dir + ` 不可用（` + err.Error() + `），尝试下一候选`)
		}
	}
	noteLogChainIssue(`全部日志目录候选不可用，回退 ` + fallbackLogDir)
	if err := ensureWritableLogDir(fallbackLogDir); err != nil {
		noteLogChainIssue(`回退日志目录 ` + fallbackLogDir + ` 仍不可写（` + err.Error() + `），尝试临时目录`)
		tmp := filepath.Join(os.TempDir(), tempLogDirName)
		if tmpErr := ensureWritableLogDir(tmp); tmpErr != nil {
			noteLogChainIssue(`临时日志目录 ` + tmp + ` 仍不可写（` + tmpErr.Error() + `），文件日志将降级为控制台`)
			return fallbackLogDir
		}
		noteLogChainIssue(`日志写入临时目录 ` + tmp + `（重启后丢失，请修正 GOPANEL_LOG_DIR 属主）`)
		return tmp
	}
	return fallbackLogDir
}

// ensureWritableLogDir 创建目录并实际探测写权限。
//
// 只调用 MkdirAll 不够：目录已存在时 MkdirAll 直接返回 nil，即便属主是 root、
// 当前进程无权写入；随后打开日志文件才失败，日志链路已经断掉。容器里把
// /app/logs 挂成 root 属主、进程以非 root 运行就是典型现场。这里用临时文件
// 做真实写入探测，失败即回退下一候选。
func ensureWritableLogDir(dir string) error {
	// #nosec G703 -- 路径来自固定候选目录清单（配置项 / /var/log/gopanel / data/logs）
	if err := os.MkdirAll(dir, 0o750); err != nil {
		if os.IsPermission(err) {
			return errors.New(`目录不可写（权限不足）`)
		}
		return err
	}
	f, err := os.CreateTemp(dir, `.gopanel-writecheck-*`)
	if err != nil {
		// 不把临时文件名放进错误：随机后缀会让「同一权限问题」在 Init/Reload
		// 两次探测时被当成不同告警，重复刷屏。
		if os.IsPermission(err) {
			return errors.New(`目录不可写（权限不足）`)
		}
		return fmt.Errorf(`目录不可写: %w`, err)
	}
	name := f.Name()
	closeErr := f.Close()
	// #nosec G703 -- name 是 os.CreateTemp 在已校验目录里生成的临时文件，不是外部输入
	_ = os.Remove(name)
	if closeErr != nil {
		return closeErr
	}
	return nil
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
