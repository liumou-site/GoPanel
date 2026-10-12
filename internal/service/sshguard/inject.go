// inject.go 注入上游 ssh-guardian 日志处理器（v1.5.6 新增 SetLogHandler）。
//
// 注入后库内全部经 LanguageManager 输出的日志（备份 / 检查 / 恢复明细、
// 失败原因等，随 RunOnce 周期产生）转发到面板日志系统——主日志 + 专用
// ssh-guardian.log 双写（见日志包 SSHGuardian*），不再输出到库默认的
// console logger，守护全过程有据可查。处理器为进程级单例，面板是库的
// 唯一宿主，注入一次常驻即可。
package sshguard

import (
	sshguardlib "cnb.cool/liuyi178/ssh-guardian/model"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// injectLogHandler 安装上游日志注入（幂等；重复调用仅覆盖处理器引用，
// 不会叠加）。级别映射到面板日志体系，Debug 明细仅落文件不上终端。
func injectLogHandler() {
	sshguardlib.SetLogHandler(func(level sshguardlib.LogLevel, message string) {
		switch level {
		case sshguardlib.LevelDebug:
			logger.SSHGuardianDebug(message)
		case sshguardlib.LevelWarn:
			logger.SSHGuardianWarn(message)
		case sshguardlib.LevelError:
			logger.SSHGuardianError(message)
		default:
			logger.SSHGuardianInfo(message)
		}
	})
}
