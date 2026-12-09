// rescue.go 自定义 SSH 服务名的接管逻辑。
//
// 上游守护库不提供服务名配置项：重启 SSH 时固定用内部探测的 ssh/sshd
// （库 detect.go / restart.go），所以用户指定的服务名由面板自行负责 ——
// 每个监控周期开始前先确认该服务在运行，未运行则立即按该服务名重启。
// 端口一旦恢复监听，随后库的 RunOnce 检查即通过，不会触发库内部的服务名
// 探测，从而避免「守护把另一个服务重启了」；面板抢救失败时仍会走库的兜底
// 恢复流程，失败原因在守护日志中可见。
package sshguard

import (
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// restartWait 按自定义服务名重启后等待端口恢复的时间（与库重启后的等待口径一致）
const restartWait = 3 * time.Second

// rescueCustomService 自定义服务名接管：服务非运行状态时按该服务名重启。
// 未配置自定义服务名（按环境自动探测）时不做任何动作。
func rescueCustomService(custom *CustomConfig) {
	if custom == nil || strings.Compare(custom.Service, ``) == 0 {
		return
	}
	unit := custom.Service + `.service`
	if out, err := runCommand(`systemctl`, `is-active`, unit); err == nil && strings.Compare(strings.TrimSpace(out), `active`) == 0 {
		return
	}
	appendLoopLog(fmt.Sprintf(`自定义 SSH 服务 %s 未运行，按该服务名重启`, unit))
	out, err := runCommand(`systemctl`, `restart`, unit)
	if err != nil {
		detail := strings.TrimSpace(out)
		if strings.Compare(detail, ``) == 0 {
			detail = err.Error()
		}
		appendLoopLog(fmt.Sprintf(`按自定义服务名重启 %s 失败: %s`, unit, detail))
		logger.SSHGuardianWarn(`按自定义服务名重启 SSH 服务失败`,
			zap.String(`service`, unit), zap.String(`detail`, detail))
		return
	}
	appendLoopLog(fmt.Sprintf(`已按自定义服务名重启 %s，等待端口恢复`, unit))
	logger.SSHGuardianInfo(`已按自定义服务名重启 SSH 服务`, zap.String(`service`, unit))
	time.Sleep(restartWait)
}
