// daemon_restart_result.go 安全重启结果的组装与报告生成。
//
// 与 daemon_restart.go 的流程分离：那边回答「怎么重启」，这边回答
// 「重启之后怎么把话说清楚」—— 结论、逐步记录、可复制的报告、以及
// 无论如何都要附上的守护进程日志。结果里四个状态各自对应一种现场：
// 成功 / 预检未通过（没重启）/ 已还原（恢复原状）/ 未恢复（需人工介入）。

package container

import (
	"fmt"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// precheckFailedResult 预检失败时的结果（未重启，Docker 保持原状）。
func (s *Service) precheckFailedResult(rc *restartContext, start time.Time, err error) *RestartResult {
	summary := `配置预检未通过，未执行重启（Docker 保持原状）：` + err.Error()
	logger.Error(`Docker 重启前预检失败`, zap.Error(err))
	// 日志只取一次：每次读取都会拉一次 journalctl，没必要为了填充两个字段读两遍
	logs := s.DaemonServiceLogs()
	return &RestartResult{
		Status:         RestartStatusPrecheckFailed,
		ElapsedSeconds: int(time.Since(start).Seconds()),
		Summary:        summary,
		Report:         buildRestartReport(summary, rc, logs, false),
		BackupPath:     backupPathOf(rc.backup),
		Steps:          rc.steps,
		Advisories:     rc.advisories,
		Logs:           logs,
	}
}

// successResult 重启成功的结果。
func (s *Service) successResult(rc *restartContext, start time.Time, elapsed int) *RestartResult {
	summary := fmt.Sprintf(`Docker 守护进程已重启并恢复就绪（耗时 %d 秒）`, elapsed)
	logger.Info(`Docker 守护进程已重启并恢复就绪`, zap.Int(`elapsed_seconds`, elapsed))
	logs := s.DaemonServiceLogs()
	return &RestartResult{
		Status:         RestartStatusSuccess,
		Restarted:      true,
		ElapsedSeconds: int(time.Since(start).Seconds()),
		Summary:        summary,
		Report:         buildRestartReport(summary, rc, logs, true),
		BackupPath:     backupPathOf(rc.backup),
		Steps:          rc.steps,
		Advisories:     rc.advisories,
		Logs:           logs,
	}
}

// restoreAndRestart 还原旧配置并重启；成功返回 nil，失败返回错误。
// 结果同时写入 rc 的步骤记录与 restored 标记。
func (s *Service) restoreAndRestart(rc *restartContext) error {
	restoreStart := time.Now()
	if rc.backup == nil {
		err := fmt.Errorf(`无可用备份，无法自动还原`)
		rc.step(`还原旧配置`, false, err.Error(), time.Since(restoreStart))
		return err
	}
	if err := restoreDaemonJSON(rc.backup); err != nil {
		rc.step(`还原旧配置`, false, err.Error(), time.Since(restoreStart))
		return err
	}
	rc.restored = true
	rc.step(`还原旧配置`, true, describeDaemonBackup(rc.backup), time.Since(restoreStart))

	restartStart := time.Now()
	restartErr := s.systemctlRestart()
	rc.step(`重启恢复`, restartErr == nil, errText(restartErr), time.Since(restartStart))
	if restartErr != nil {
		return restartErr
	}
	waitStart := time.Now()
	_, waitErr := s.waitDaemonReady(time.Now())
	rc.step(`校验服务是否恢复`, waitErr == nil, errText(waitErr), time.Since(waitStart))
	return waitErr
}

// failureResult 重启失败（含还原后仍失败）的结果。
func (s *Service) failureResult(rc *restartContext, start time.Time, firstErr, restoreErr error) *RestartResult {
	logs := s.DaemonServiceLogs()
	res := &RestartResult{
		Status:         RestartStatusFailed,
		Restored:       rc.restored,
		ElapsedSeconds: int(time.Since(start).Seconds()),
		BackupPath:     backupPathOf(rc.backup),
		Steps:          rc.steps,
		Advisories:     rc.advisories,
		Logs:           logs,
	}
	switch restoreErr {
	case nil:
		// 还原成功：重启虽然失败，但现场已经回到改配置之前
		res.Status = RestartStatusRestored
		res.Restarted = true
		res.Summary = fmt.Sprintf(`重启失败，已还原旧配置并重启恢复（总耗时 %d 秒）：%s`,
			res.ElapsedSeconds, errText(firstErr))
	default:
		// 最坏情况：新配置起不来、旧配置也回不去，Docker 可能仍在停摆
		res.MustKnow = true
		res.Summary = fmt.Sprintf(`重启失败且还原后仍无法恢复，Docker 可能处于不可用状态（总耗时 %d 秒）：%s`,
			res.ElapsedSeconds, errText(firstErr))
	}
	res.Report = buildRestartReport(res.Summary, rc, res.Logs, res.Restarted)
	logger.Error(`Docker 安全重启失败`,
		zap.String(`status`, res.Status), zap.Bool(`must_know`, res.MustKnow),
		zap.Error(firstErr), zap.Error(restoreErr))
	return res
}

// systemctlRestart 执行 systemctl restart docker。
func (s *Service) systemctlRestart() error {
	res := gcsexec.Run(120, `systemctl`, `restart`, `docker`)
	if res.Err == nil {
		return nil
	}
	detail := strings.TrimSpace(res.Output)
	if strings.Compare(detail, ``) == 0 {
		detail = res.Err.Error()
	}
	return fmt.Errorf(`systemctl restart docker 失败: %s`, detail)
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
				fmt.Errorf(`docker API 在 %d 秒内未恢复就绪，服务可能启动失败`,
					int(daemonRestartWait.Seconds()))
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// backupPathOf 备份路径（无备份为空）。
func backupPathOf(b *daemonBackup) string {
	if b == nil || !b.Existed {
		return ``
	}
	return b.Path
}

// errText 错误的展示文本（nil 时为空）。
func errText(err error) string {
	if err == nil {
		return ``
	}
	return err.Error()
}

// buildRestartReport 组装可复制的重启报告：结论 + 步骤 + 守护进程日志。
// 界面里的内容能折叠，报告不行 —— 用户往往会把它整段贴到别处求助，
// 所以这里按「结论在前、证据在后」的顺序写全。
func buildRestartReport(summary string, rc *restartContext, logs *DaemonLogs, ok bool) string {
	var sb strings.Builder
	sb.WriteString(`【Docker 重启报告】` + "\n")
	sb.WriteString(`结论：` + summary + "\n")
	if !ok && len(rc.steps) > 0 {
		sb.WriteString("注意：本次重启未成功，请核对下面的步骤与日志。" + "\n")
	}
	if len(rc.advisories) > 0 {
		sb.WriteString("\n【配置提醒】\n")
		for _, a := range rc.advisories {
			sb.WriteString("- " + a + "\n")
		}
	}
	sb.WriteString("\n【执行步骤】\n")
	for i, st := range rc.steps {
		mark := `✔`
		if !st.Ok {
			mark = `✘`
		}
		fmt.Fprintf(&sb, "%d. %s %s（%d 秒）", i+1, mark, st.Name, st.ElapsedSeconds)
		if strings.Compare(st.Detail, ``) != 0 {
			sb.WriteString(` — ` + st.Detail)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("\n【Docker 服务最近日志】\n")
	if logs == nil || logs.LineCount == 0 {
		note := `未读取到日志`
		if logs != nil && strings.Compare(logs.Note, ``) != 0 {
			note = logs.Note
		}
		sb.WriteString(note + "\n")
		return sb.String()
	}
	fmt.Fprintf(&sb, "来源：%s（%d 行）\n", logs.Source, logs.LineCount)
	sb.WriteString(logs.Lines + "\n")
	return sb.String()
}
