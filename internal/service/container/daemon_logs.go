// daemon_logs.go Docker 守护进程（docker.service）最近日志的读取。
//
// 容器有 `docker logs`，守护进程本身没有 —— 它起不来的时候，唯一能说明原因
// 的文字在 journald 里。这条日志是「重启失败」这条路径上最有用的东西：
// 用户拿到的不是一句「重启失败」，而是 dockerd 自己说的那句话。
//
// 两级取值，逐级降级：
//  1. journalctl -u docker.service（systemd 环境的标准来源，需 root 读 journal）；
//  2. /var/log/docker.log（部分发行版 / 手动配置的 daemon 日志文件）。
// 两级都取不到时不报错，返回空内容 + 说明 —— 日志缺失不该盖过「重启失败」本身。

package container

import (
	"os"
	"strconv"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// 守护进程日志相关常量。
const (
	// daemonLogLines 返回的日志行数（最近 N 条）
	daemonLogLines = 200
	// daemonLogTimeout journalctl 读取超时（秒）
	daemonLogTimeout = 15
	// daemonLogSourceJournal journald 来源
	daemonLogSourceJournal = `journald`
	// daemonFallbackLogFile 手动配置的 dockerd 日志文件（journald 不可读时的兜底）
	daemonFallbackLogFile = `/var/log/docker.log`
	// daemonLogTailMaxBytes 日志文件兜底读取的字节上限（防超大文件整读）
	daemonLogTailMaxBytes = 1 << 20
)

// DaemonLogs Docker 守护进程最近日志。
type DaemonLogs struct {
	// Lines 日志文本（最近 N 条，按时间正序；空表示取不到）
	Lines string `json:"lines"`
	// Source 日志来源：journald / /var/log/docker.log（取不到为空）
	Source string `json:"source"`
	// LineCount 返回的行数
	LineCount int `json:"line_count"`
	// Note 取不到日志时的说明（取到时为空）
	Note string `json:"note,omitempty"`
}

// DaemonServiceLogs 读取 Docker 守护进程最近 daemonLogLines 条日志。
//
// 永不返回错误：日志读不到是一种「结果」（Note 说明原因），不是异常。
// 调用方要展示的是「重启怎么样 + 出什么事了」，日志缺失只能让第二段变短，
// 不能把第一段也吞掉。
func (s *Service) DaemonServiceLogs() *DaemonLogs {
	out := &DaemonLogs{}
	if lines, ok := journalDaemonLogs(); ok {
		out.Lines, out.Source = lines, daemonLogSourceJournal
		out.LineCount = countLines(lines)
		return out
	}
	if lines, ok := fileDaemonLogs(); ok {
		out.Lines, out.Source = lines, daemonFallbackLogFile
		out.LineCount = countLines(lines)
		return out
	}
	out.Note = `未读取到 Docker 服务日志：需要 root 权限读取 journald（journalctl -u docker.service），` +
		`且 ` + daemonFallbackLogFile + ` 不存在`
	logger.Warn(`Docker 守护进程日志不可读`, zap.String(`note`, out.Note))
	return out
}

// journalDaemonLogs 经 journalctl 读取 docker.service 最近日志。
func journalDaemonLogs() (string, bool) {
	if strings.Compare(gcsexec.LookPath(`journalctl`), ``) == 0 {
		return ``, false
	}
	res := gcsexec.Run(daemonLogTimeout, `journalctl`, `-u`, `docker.service`,
		`--no-pager`, `-n`, strconv.Itoa(daemonLogLines), `--output=short-iso`)
	if res.Err != nil {
		logger.Debug(`journalctl 读取 Docker 日志失败`, zap.Error(res.Err))
		return ``, false
	}
	text := strings.TrimRight(res.Output, "\n")
	if strings.Compare(strings.TrimSpace(text), ``) == 0 {
		return ``, false
	}
	if strings.Contains(text, `No entries`) || strings.Contains(text, `-- No entries --`) {
		return ``, false
	}
	return text, true
}

// fileDaemonLogs 读取 dockerd 日志文件末尾若干行（journald 不可用时的兜底）。
func fileDaemonLogs() (string, bool) {
	// #nosec G304 -- 路径为固定的 dockerd 日志文件常量路径
	raw, err := os.ReadFile(daemonFallbackLogFile)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Debug(`读取 dockerd 日志文件失败`, zap.Error(err))
		}
		return ``, false
	}
	if len(raw) > daemonLogTailMaxBytes {
		raw = raw[len(raw)-daemonLogTailMaxBytes:]
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) > daemonLogLines {
		lines = lines[len(lines)-daemonLogLines:]
	}
	text := strings.Join(lines, "\n")
	if strings.Compare(strings.TrimSpace(text), ``) == 0 {
		return ``, false
	}
	return text, true
}

// countLines 统计文本行数（空文本为 0，结尾换行不计作额外一行）。
func countLines(text string) int {
	text = strings.TrimRight(text, "\n")
	if strings.Compare(strings.TrimSpace(text), ``) == 0 {
		return 0
	}
	return strings.Count(text, "\n") + 1
}
