// loop.go 面板内置的 SSH 守护监控循环：可启停、随面板重启自动恢复。
//
// 监控周期直接复用上游 ssh-guardian 的 Info.RunOnce 功能模块（备份→检查→
// 恢复一次完整周期），不再在面板内用底层原语手工编排恢复流程；循环本身
// 仍由面板持有生命周期：开启即启动、关闭即停止，不依赖独立 systemd 服务。
//
// 自定义 SSH 服务名不在库能力范围内（库无该配置项，重启时固定用内部探测的
// ssh/sshd），由面板在周期开始前接管检查与抢救（见 rescue.go）。
package sshguard

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	sshguardlib "cnb.cool/liuyi178/ssh-guardian/model"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// loopLogMax 日志环形缓冲上限
const loopLogMax = 200

var (
	loopMu       sync.Mutex
	loopStop     chan struct{} // 非 nil 表示循环运行中
	loopDone     chan struct{} // 循环退出信号（供 stop 等待）
	loopStarted  time.Time     // 本次循环启动时刻（运行时长展示用）
	loopLogMu    sync.Mutex
	loopLogLines = []string{} // 守护事件环形缓冲（Logs 接口数据源）
)

// loopCtx 监控循环上下文：库 Info（备份 / 检查 / 恢复）与面板侧自定义配置
// （服务名由面板接管，库不提供该配置项）。
type loopCtx struct {
	info   *sshguardlib.Info
	custom *CustomConfig
}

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
	ctx, err := buildLoopCtx()
	if err != nil {
		loopMu.Unlock()
		return err
	}
	loopStop, loopDone, loopStarted = stop, done, time.Now()
	loopMu.Unlock()

	statLoad() // 载入历史统计（面板重启后延续）
	go runLoop(ctx, stop, done)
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

// buildLoopCtx 从守护配置构建监控循环上下文（Dst 装配同库 Start）。
func buildLoopCtx() (*loopCtx, error) {
	cfg, err := sshguardlib.LoadConfig(guardianConfigFile)
	if err != nil {
		return nil, fmt.Errorf(`读取守护配置失败: %w`, err)
	}
	if cfg == nil || cfg.Service.Interval <= 0 || strings.Compare(cfg.Paths.Source, ``) == 0 {
		return nil, errors.New(`守护配置不完整，请重新开启守护`)
	}
	isDefault := sshguardlib.IsDefault(true, false)
	dst := cfg.Paths.BackupDir
	if !isDefault {
		dst = joinPath(cfg.Paths.BackupDir, `openssh`)
	}
	// 经 NewInfo 构造（Cmd 由库内部创建），再覆盖本面板特有的字段；
	// 不自行实例化 gcs，避免把具体 gcs 模块的类型泄漏到调用方。
	info := sshguardlib.NewInfo(sshguardlib.NewInfoParams{
		Source: cfg.Paths.Source,
		Target: cfg.Paths.BackupDir,
		Port:   cfg.Service.ListenPort,
	})
	info.Dst = dst
	info.Interval = cfg.Service.Interval
	info.China = true
	info.Default = isDefault
	return &loopCtx{info: info, custom: getCustom()}, nil
}

// runLoop 监控循环主体：启动即执行一次完整监控周期（含初始备份与首次检查，
// 同库 Start 语义），随后按间隔调度 RunOnce，由面板持有生命周期。
func runLoop(ctx *loopCtx, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	failStreak := 0
	tick(ctx, &failStreak)
	appendLoopLog(fmt.Sprintf(`监控循环已启动（间隔 %d 秒，源配置 %s，SSH 服务 %s）`,
		ctx.info.Interval, ctx.info.Source, effectiveService(ctx.custom)))
	ticker := time.NewTicker(time.Duration(ctx.info.Interval) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			appendLoopLog(`监控循环已停止`)
			return
		case <-ticker.C:
			tick(ctx, &failStreak)
		}
	}
}

// tick 单次完整监控周期：先按自定义服务名接管（未运行时抢救重启），再调用库
// RunOnce（备份→检查→恢复）。
// 周期失败仅记日志（含面板环形缓冲），不中断监控循环；同时累计监控周期数，
// 周期开始前检出 SSH 异常、结束时已恢复正常则累计一次成功恢复。
// failStreak 由调用方维护连续失败计数：首次失败输出完整错误，持续失败时
// 在消息中带上计数（同一错误逐周期刷屏时仍能看出已持续多久）。
func tick(ctx *loopCtx, failStreak *int) {
	rescueCustomService(ctx.custom) // 自定义服务名接管（未配置时无动作）
	abnormal := !sshListening(ctx.info)
	if err := ctx.info.RunOnce(); err != nil {
		*failStreak++
		statRecordCheck()
		msg := err.Error()
		if *failStreak > 1 {
			msg = fmt.Sprintf(`%s（连续第 %d 个周期失败）`, msg, *failStreak)
		}
		appendLoopLog(`监控周期失败: ` + msg)
		logger.SSHGuardianWarn(`SSH 守护监控周期失败`, zap.Int(`连续失败周期数`, *failStreak), zap.Error(err))
		return
	}
	*failStreak = 0
	statRecordCheck()
	if abnormal {
		statRecordRecover()
		appendLoopLog(`SSH 服务异常已自动恢复`)
		logger.SSHGuardianWarn(`SSH 守护已自动恢复 SSH 服务`)
	}
}

// sshListening 只读预检：SSH 端口当前是否监听（与库内端口探测口径一致，
// 仅 TCP 建连即断，不触发任何服务操作）。
func sshListening(info *sshguardlib.Info) bool {
	addr := net.JoinHostPort(`127.0.0.1`, strconv.Itoa(info.Port))
	conn, err := net.DialTimeout(`tcp`, addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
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
