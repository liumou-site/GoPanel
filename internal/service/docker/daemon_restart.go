// daemon_restart.go Docker 守护进程重启。
//
// 与 daemon_config.go 闭环：修改 /etc/docker/daemon.json 后需重启守护进程生效。
// 重启为高危操作——运行中的容器随守护进程一起停止（live-restore=true 除外），
// 因此必须由调用方携带用户逐字输入的确认文案「确认重启」才执行，
// 防止误触或 CSRF 式误操作。

package docker

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/moby/moby/client"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// RestartConfirmText 重启 Docker 的确认文案（用户必须逐字输入）
const RestartConfirmText = `确认重启`

// daemonRestartWait Docker 重启后等待 API 恢复的最长时间
const daemonRestartWait = 60 * time.Second

// ErrRestartConfirm 确认文案不匹配（拒绝执行）
var ErrRestartConfirm = errors.New(`请输入「确认重启」以确认操作`)

// RestartDaemon 重启宿主机 Docker 守护进程（systemctl restart docker）。
//
//	confirm 必须与 RestartConfirmText 完全一致，否则返回 ErrRestartConfirm；
//	重启后轮询 Docker API 直至恢复（最长 daemonRestartWait），返回耗时秒数。
func (s *Service) RestartDaemon(confirm string) (int, error) {
	// 逐字匹配（不裁剪空白）：高危操作按最严格口径校验
	if confirm != RestartConfirmText {
		return 0, ErrRestartConfirm
	}
	logger.Info(`开始重启 Docker 守护进程`, zap.String(`confirm`, confirm))
	start := time.Now()
	if res := gcsexec.Run(120, `systemctl`, `restart`, `docker`); res.Err != nil {
		detail := strings.TrimSpace(res.Output)
		if detail == `` {
			detail = res.Err.Error()
		}
		logger.Error(`重启 Docker 失败`, zap.String(`detail`, detail))
		return 0, fmt.Errorf(`重启 Docker 失败: %s`, detail)
	}
	// systemctl 返回只代表重启指令完成，API 就绪需要再轮询确认
	elapsed, err := s.waitDaemonReady(start)
	if err != nil {
		logger.Error(`Docker 重启后 API 未按时恢复`, zap.Int(`elapsed_seconds`, elapsed), zap.Error(err))
		return elapsed, err
	}
	logger.Info(`Docker 守护进程已重启并恢复就绪`, zap.Int(`elapsed_seconds`, elapsed))
	return elapsed, nil
}

// waitDaemonReady 轮询 Docker API 直至恢复，返回自 start 起的耗时秒数；
// 超时返回错误（守护进程可能仍在启动，调用方据实提示）。
func (s *Service) waitDaemonReady(start time.Time) (int, error) {
	deadline := time.Now().Add(daemonRestartWait)
	for {
		if cli, err := s.Client(); err == nil {
			ctx, cancel := withTimeout(queryTimeout)
			_, pingErr := cli.Ping(ctx, client.PingOptions{})
			cancel()
			_ = cli.Close()
			if pingErr == nil {
				return int(time.Since(start).Seconds()), nil
			}
		}
		if time.Now().After(deadline) {
			return int(time.Since(start).Seconds()),
				fmt.Errorf(`重启指令已完成，但 Docker API 在 %d 秒内未恢复就绪，请检查服务状态（journalctl -u docker）`, int(daemonRestartWait.Seconds()))
		}
		time.Sleep(500 * time.Millisecond)
	}
}
