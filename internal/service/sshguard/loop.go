// loop.go 面板内置的 SSH 守护监控循环：可启停、随面板重启自动恢复。
//
// 循环体复用上游 ssh-guardian 导出原语（CheckAndRestartService / RestoreSSH*
// / CreateSshService / RestartSshdService），按库 Start 的恢复流程编排，
// 但由面板持有生命周期：开启即启动、关闭即停止，不再依赖独立 systemd 服务。
package sshguard

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gitee.com/liumou_site/gcs/v2"
	sshguardlib "gitee.com/liumou_site/ssh-guardian/model"
	"go.uber.org/zap"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
)

// loopLogMax 日志环形缓冲上限
const loopLogMax = 200

var (
	loopMu       sync.Mutex
	loopStop     chan struct{} // 非 nil 表示循环运行中
	loopDone     chan struct{} // 循环退出信号（供 stop 等待）
	loopStarted  time.Time     // 本次循环启动时刻（运行时长展示用）
	loopLogMu    sync.Mutex
	loopLogLines []string // 守护事件环形缓冲（Logs 接口数据源）
)

// loopRunning 监控循环是否运行中。
func loopRunning() bool {
	loopMu.Lock()
	defer loopMu.Unlock()
	return loopStop != nil
}

// startLoop 启动监控循环（已在运行时幂等返回）。
func startLoop() error {
	loopMu.Lock()
	if loopStop != nil {
		loopMu.Unlock()
		return nil
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	info, err := buildLoopInfo()
	if err != nil {
		loopMu.Unlock()
		return err
	}
	loopStop, loopDone, loopStarted = stop, done, time.Now()
	loopMu.Unlock()

	go runLoop(info, stop, done)
	return nil
}

// stopLoop 停止监控循环（未运行时幂等）。
func stopLoop() {
	loopMu.Lock()
	stop, done := loopStop, loopDone
	loopStop, loopDone = nil, nil
	loopMu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// 恢复流程中的 systemctl 操作最长数十秒，不阻塞管理接口；循环会在
		// 下一个 tick 发现 stop 关闭后自行退出
	}
}

// buildLoopInfo 从守护配置构建监控循环的库 Info（等价库 Start 的装配）。
func buildLoopInfo() (*sshguardlib.Info, error) {
	cfg, err := sshguardlib.LoadConfig(guardianConfigFile)
	if err != nil {
		return nil, fmt.Errorf(`读取守护配置失败: %w`, err)
	}
	if cfg == nil || cfg.Service.Interval <= 0 || cfg.Paths.Source == `` {
		return nil, errors.New(`守护配置不完整，请重新开启守护`)
	}
	return &sshguardlib.Info{
		Source:   cfg.Paths.Source,
		Target:   cfg.Paths.BackupDir,
		Port:     cfg.Service.ListenPort,
		Interval: cfg.Service.Interval,
		China:    true,
		Default:  sshguardlib.IsDefault(true, false),
		Cmd:      gcs.NewShell(),
	}, nil
}

// runLoop 监控循环主体：每间隔一个 tick 检查 sshd，异常时执行恢复流程。
func runLoop(info *sshguardlib.Info, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	// 初始备份（同库 Start：目标已有备份时内部自动跳过）
	if info.Default {
		if err := info.DefaultBackupStart(); err != nil {
			appendLoopLog(`初始备份失败: ` + err.Error())
			logger.Warn(`SSH 守护初始备份失败`, zap.Error(err))
		}
	} else if err := info.CheckAndCopyBackup(); err != nil {
		appendLoopLog(`初始备份失败: ` + err.Error())
		logger.Warn(`SSH 守护初始备份失败`, zap.Error(err))
	}
	appendLoopLog(fmt.Sprintf(`监控循环已启动（间隔 %d 秒，源配置 %s）`, info.Interval, info.Source))
	ticker := time.NewTicker(time.Duration(info.Interval) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			appendLoopLog(`监控循环已停止`)
			return
		case <-ticker.C:
			tick(info)
		}
	}
}

// tick 单次监控：检查 sshd 运行 / 端口 / 配置完整性，异常时恢复。
func tick(info *sshguardlib.Info) {
	if err := sshguardlib.CheckAndRestartService(info); err == nil {
		return // 服务正常（内部无动作，不产生日志噪音）
	}
	appendLoopLog(`SSH 服务检查未通过，执行恢复流程`)
	if err := sshguardlib.MkdirRun(); err != nil {
		appendLoopLog(`运行目录创建失败: ` + err.Error())
		return
	}
	var err error
	if info.Default {
		err = info.RestoreSSHDefaultStart()
	} else {
		err = info.RestoreSSH()
	}
	if err != nil {
		appendLoopLog(`SSH 配置还原失败: ` + err.Error())
		logger.Warn(`SSH 守护配置还原失败`, zap.Error(err))
		return
	}
	if err := info.CreateSshService(); err != nil {
		appendLoopLog(`SSH 服务单元修复失败: ` + err.Error())
		return
	}
	if !info.Default {
		if err := info.CreateSymlink(); err != nil {
			appendLoopLog(`SSH 符号链接修复失败: ` + err.Error())
			return
		}
	}
	if err := info.RestartSshdService(); err != nil {
		appendLoopLog(`SSH 服务重启失败: ` + err.Error())
		return
	}
	appendLoopLog(`SSH 服务已恢复`)
	logger.Warn(`SSH 守护已自动恢复 SSH 服务`)
}

// loopLogs 取最近 lines 条守护日志（时间倒序返回最新在前）。
func loopLogs(lines int) string {
	loopLogMu.Lock()
	defer loopLogMu.Unlock()
	out := make([]string, 0, lines)
	for i := len(loopLogLines) - 1; i >= 0 && len(out) < lines; i-- {
		out = append(out, loopLogLines[i])
	}
	return strings.Join(out, "\n")
}

// appendLoopLog 追加一条守护事件到环形缓冲。
func appendLoopLog(msg string) {
	loopLogMu.Lock()
	defer loopLogMu.Unlock()
	loopLogLines = append(loopLogLines, time.Now().Format(`2006-01-02 15:04:05 `)+msg)
	if len(loopLogLines) > loopLogMax {
		loopLogLines = loopLogLines[len(loopLogLines)-loopLogMax:]
	}
}
