// logchain.go 日志链路降级诊断与状态快照。
//
// 日志目录不可写、日志文件打不开、级别配置非法都曾只写裸 stderr：
// 容器日志聚合与「运行日志」导出看不到，启动自检里也没有文件落盘状态，
// 排障时只能从「日志里没有日志」反推。这里把这些事件统一排队、补记到
// 结构化日志，并提供 Status 供两个入口的启动自检输出。
package logger

import (
	"fmt"
	"os"
	"sync"

	"go.uber.org/zap"
)

var (
	// logIssueMu 保护「日志链路降级」待写入清单
	logIssueMu sync.Mutex
	// pendingLogIssues 日志器尚未就绪时暂存的链路告警（建好后补记）
	pendingLogIssues []string
	// logIssueSeen 已报告过的链路告警（按详情去重，避免 Init + Reload 重复刷屏）
	logIssueSeen = map[string]struct{}{}
)

// activateLogger 安装新日志器并把启动早期暂存的链路告警补记进去。
// 只赋值不补记会让「目录不可写 / 文件打不开」只留在裸 stderr，容器日志
// 聚合与运行日志导出都看不到，排障时仍是一段断链。
func activateLogger(l *zap.Logger) {
	Logger = l
	zap.ReplaceGlobals(l)
	bridgeSlog(l) // 标准响应库走 log/slog，接到同一 zap 输出链路
	flushLogChainIssues(l)
}

// noteLogChainIssue 记录一条日志链路降级事件：按详情去重后排队等日志器就绪
// 补记结构化字段，同时写裸 stderr 保证日志器尚未就绪时也可见。
func noteLogChainIssue(detail string) {
	logIssueMu.Lock()
	if _, seen := logIssueSeen[detail]; seen {
		logIssueMu.Unlock()
		return
	}
	logIssueSeen[detail] = struct{}{}
	pendingLogIssues = append(pendingLogIssues, detail)
	logIssueMu.Unlock()
	_, _ = fmt.Fprintln(os.Stderr, `logger: `+detail)
}

// flushLogChainIssues 把暂存告警写入当前日志器（主日志与专用日志共用该链路）。
func flushLogChainIssues(l *zap.Logger) {
	if l == nil {
		return
	}
	logIssueMu.Lock()
	issues := pendingLogIssues
	pendingLogIssues = nil
	logIssueMu.Unlock()
	for _, issue := range issues {
		l.Warn(`日志链路降级`, zap.String(`detail`, issue))
	}
}

// ChainStatus 日志输出链路状态（启动自检与排障用）。
// FileReady=false 且 Output 含 file 时，说明文件日志已降级为控制台。
type ChainStatus struct {
	// Output 配置的输出模式文本：console / file / console,file
	Output string
	// Dir 实际落盘目录（已做过可写探测）
	Dir string
	// FilePath 主日志文件路径
	FilePath string
	// FileReady 主日志文件是否已成功打开
	FileReady bool
}

// Status 返回当前日志链路状态。目录探测与文件句柄查询都是只读的。
func Status() ChainStatus {
	path := logFilePath()
	fileTargetsMu.Lock()
	_, ok := fileTargets[path]
	fileTargetsMu.Unlock()
	return ChainStatus{
		Output:    lastMode.String(),
		Dir:       logDir(),
		FilePath:  path,
		FileReady: ok,
	}
}

// String 输出模式文本（与 EnvLogOutput 的规范写法一致）
func (m outputMode) String() string {
	switch m {
	case outputConsole:
		return `console`
	case outputFile:
		return `file`
	default:
		return `console,file`
	}
}
