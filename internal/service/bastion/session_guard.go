// session_guard.go 会话录制启动与空闲超时看护。
package bastion

import (
	"sync/atomic"
	"time"

	bastiondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 空闲超时参数
const (
	// defaultIdleTimeout 默认空闲超时（超时后主动断开会话）
	defaultIdleTimeout = 30 * time.Minute
)

// idleCheckInterval 空闲检查周期（变量而非常量，便于测试缩短）
var idleCheckInterval = 30 * time.Second

// idleTimeoutNanos 空闲超时纳秒值（0 表示不启用空闲超时）
var idleTimeoutNanos int64 = int64(defaultIdleTimeout)

// SetIdleTimeout 设置会话空闲超时，0 表示关闭该能力（供系统设置与测试调用）。
func SetIdleTimeout(d time.Duration) {
	if d < 0 {
		d = 0
	}
	atomic.StoreInt64(&idleTimeoutNanos, int64(d))
}

// IdleTimeout 当前生效的空闲超时。
func IdleTimeout() time.Duration {
	return time.Duration(atomic.LoadInt64(&idleTimeoutNanos))
}

// startSessionRecorder 为会话创建 asciinema 录制器。
// 创建失败时降级为「不录制」，仅告警，不阻断终端使用。
func startSessionRecorder(live *LiveSession, rows, cols int) {
	if live == nil {
		return
	}
	w, rel, err := defaultReplayStore.Create(live.SessionID, live.StartedAt)
	if err != nil {
		logger.Warn(`创建会话录制文件失败，本次会话不录制`,
			zap.String(`session_id`, live.SessionID), zap.Error(err))
		return
	}
	rec, err := NewSessionRecorder(&recorderParams{
		Writer: w, Path: rel, Cols: cols, Rows: rows, Title: live.Account,
	})
	if err != nil {
		_ = w.Close()
		logger.Warn(`初始化会话录制器失败，本次会话不录制`,
			zap.String(`session_id`, live.SessionID), zap.Error(err))
		return
	}
	live.AttachRecorder(rec)
}

// guardIdle 空闲超时看护：到点后请求结束会话；stop 被关闭时退出。
func guardIdle(live *LiveSession, stop <-chan struct{}) {
	if live == nil {
		return
	}
	ticker := time.NewTicker(idleCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-live.Closed():
			return
		case <-ticker.C:
			timeout := IdleTimeout()
			if timeout <= 0 || live.IdleFor() < timeout {
				continue
			}
			logger.Info(`会话空闲超时，主动断开`,
				zap.String(`session_id`, live.SessionID), zap.Duration(`idle`, live.IdleFor()))
			live.Close(bastiondata.CloseByIdle)
			return
		}
	}
}
