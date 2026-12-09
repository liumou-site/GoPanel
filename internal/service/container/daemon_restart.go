// daemon_restart.go Docker 守护进程的安全重启。
//
// 与 daemon_config.go 闭环：修改 /etc/docker/daemon.json 后需重启守护进程生效。
// 重启是这条链路上唯一不可回退的一步 —— 配置写错时，得到的不是「配置没生效」
// 而是「Docker 起不来、全机容器停摆」。因此这里把「重启」拆成一条有出口的流程：
//
//	备份旧配置 → 预检新配置 → 重启 → 校验守护进程是否真的起来
//	                                  ├─ 起来了：完成
//	                                  └─ 没起来：还原旧配置 → 再重启 → 报告 + 日志
//
// 三个刻意的取舍：
//   - 预检失败**不动** Docker：语法都不对的配置，没必要拿全机容器去试；
//   - 还原后重启再失败（回不到原状）时，结果里 MustKnow 为真 —— 这是最坏情况，
//     必须让用户第一眼看到，而不是埋在一串成功步骤后面；
//   - 无论成败都带上最近 200 条守护进程日志：成功时它是背书，失败时它是线索。
//
// 必须由调用方携带用户逐字输入的确认文案「确认重启」才执行，防止误触。

package container

import (
	"errors"
	"fmt"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// RestartConfirmText 重启 Docker 的确认文案（用户必须逐字输入）
const RestartConfirmText = `确认重启`

// daemonRestartWait Docker 重启后等待 API 恢复的最长时间
const daemonRestartWait = 60 * time.Second

// ErrRestartConfirm 确认文案不匹配（拒绝执行）
var ErrRestartConfirm = errors.New(`请输入「确认重启」以确认操作`)

// 重启结果状态取值。
const (
	// RestartStatusSuccess 重启成功且守护进程恢复就绪
	RestartStatusSuccess = `success`
	// RestartStatusPrecheckFailed 预检未通过（未重启，配置需修正）
	RestartStatusPrecheckFailed = `precheck_failed`
	// RestartStatusRestored 重启失败，已还原旧配置并重启恢复
	RestartStatusRestored = `restored`
	// RestartStatusFailed 还原后仍无法恢复（需人工介入）
	RestartStatusFailed = `failed`
)

// RestartStep 一步执行记录（按序展示，失败的那一步自带 error）。
type RestartStep struct {
	// Name 步骤名（如「备份旧配置」）
	Name string `json:"name"`
	// Ok 该步是否成功
	Ok bool `json:"ok"`
	// Detail 该步的说明（备份路径 / 失败原因）
	Detail string `json:"detail,omitempty"`
	// ElapsedSeconds 该步耗时（秒）
	ElapsedSeconds int `json:"elapsed_seconds"`
}

// RestartResult 安全重启的完整结果（供界面逐条展示 + 报告）。
type RestartResult struct {
	// Status success / restored / failed / precheck_failed
	Status string `json:"status"`
	// Restarted 最终是否重启成功并恢复就绪
	Restarted bool `json:"restarted"`
	// Restored 是否执行过「还原旧配置」动作
	Restored bool `json:"restored"`
	// MustKnow 需要用户立刻关注（还原后仍失败：Docker 可能处于停摆状态）
	MustKnow bool `json:"must_know"`
	// ElapsedSeconds 全流程耗时（秒）
	ElapsedSeconds int `json:"elapsed_seconds"`
	// Summary 一句话结论
	Summary string `json:"summary"`
	// Report 完整报告（多行文本，可直接复制给他人）
	Report string `json:"report"`
	// BackupPath 本次备份文件路径（无备份时为空）
	BackupPath string `json:"backup_path,omitempty"`
	// Steps 步骤记录
	Steps []RestartStep `json:"steps"`
	// Advisories 非阻断提醒（如已废弃字段），重启不因它中止
	Advisories []string `json:"advisories,omitempty"`
	// Logs Docker 服务最近 200 条日志
	Logs *DaemonLogs `json:"logs"`
}

// restartContext 单次重启的共享状态（单 goroutine 串行推进，无并发写入）
type restartContext struct {
	backup   *daemonBackup
	steps    []RestartStep
	restored bool
	// advisories 预检产生的非阻断提醒（如已废弃字段），带进报告里
	advisories []string
}

// precheckDetail 预检通过时的一步说明（无提醒时只是「语法与版本校验通过」）。
func precheckDetail(p verifiedRestartConfig) string {
	if len(p.Advisories) == 0 {
		return `daemon.json 语法与版本校验通过`
	}
	return fmt.Sprintf(`daemon.json 校验通过，但有 %d 项提醒：%s`,
		len(p.Advisories), strings.Join(p.Advisories, `；`))
}

// step 记录一步的结果（步骤顺序即界面顺序）。
func (rc *restartContext) step(name string, ok bool, detail string, elapsed time.Duration) {
	rc.steps = append(rc.steps, RestartStep{
		Name: name, Ok: ok, Detail: detail, ElapsedSeconds: int(elapsed.Seconds()),
	})
}

// RestartDaemon 安全重启宿主机 Docker 守护进程。
//
//	confirm 必须与 RestartConfirmText 完全一致，否则返回 ErrRestartConfirm。
//	流程见文件头；任何情况下都返回 *RestartResult（除确认校验失败外不返回 error），
//	由调用方按 Status 决定如何呈现。
func (s *Service) RestartDaemon(confirm string) (*RestartResult, error) {
	// 逐字匹配（不裁剪空白）：高危操作按最严格口径校验
	if strings.Compare(confirm, RestartConfirmText) != 0 {
		return nil, ErrRestartConfirm
	}
	start := time.Now()
	logger.Info(`开始安全重启 Docker 守护进程`, zap.String(`confirm`, confirm))
	rc := &restartContext{}

	// 1. 备份旧配置
	backupStart := time.Now()
	backup, err := backupDaemonJSON()
	rc.backup = backup
	rc.step(`备份旧配置`, err == nil, describeDaemonBackup(backup), time.Since(backupStart))
	if err != nil {
		// 备份失败不是中止理由：预检与还原能力下降，但仍可能一次成功
		logger.Warn(`重启前备份 daemon.json 失败`, zap.Error(err))
	}

	// 2. 预检新配置（语法 / 版本都不对就不必拿全机容器试）
	checkStart := time.Now()
	precheck := s.verifyDaemonRestart()
	if precheck.Blocked {
		err := fmt.Errorf(`%s`, precheck.Reason)
		rc.step(`预检新配置`, false, err.Error(), time.Since(checkStart))
		return s.precheckFailedResult(rc, start, err), nil
	}
	rc.advisories = precheck.Advisories
	rc.step(`预检新配置`, true, precheckDetail(precheck), time.Since(checkStart))

	// 3. 重启
	restartStart := time.Now()
	firstErr := s.systemctlRestart()
	rc.step(`重启 Docker 服务`, firstErr == nil, errText(firstErr), time.Since(restartStart))
	if firstErr == nil {
		// 4a. 确认 API 真的恢复（systemctl 返回只代表指令完成）
		waitStart := time.Now()
		elapsed, waitErr := s.waitDaemonReady(start)
		rc.step(`校验服务是否恢复`, waitErr == nil, errText(waitErr), time.Since(waitStart))
		if waitErr == nil {
			// 引擎已重启：静态版本/驱动等可能变化，下一轮采集重取
			s.InvalidateStaticInfo()
			return s.successResult(rc, start, elapsed), nil
		}
		firstErr = waitErr
	}

	// 4b. 失败：还原旧配置后重启，把现场拉回重启之前
	restoreErr := s.restoreAndRestart(rc)
	return s.failureResult(rc, start, firstErr, restoreErr), nil
}
