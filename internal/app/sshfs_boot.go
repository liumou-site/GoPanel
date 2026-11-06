// sshfs_boot.go SSHFS 挂载的开机自动检查装配（面板启动编排的一个环节）。
//
// 面板以 systemd 开机自启，面板启动即「设备重启后」的触发点：后台延迟
// 15 秒（等本机网络就绪）对「启用 + 开机自动挂载」的配置逐条检查——
// 远程主机连通且远程目录存在才挂载；否则不挂载，原因落库供挂载列表展示，
// 并推送站内通知（见 internal/service/sshfs/notify.go）。
// 执行能力来自 sshfs-go SDK，检查编排见 internal/service/sshfs/boot.go。
package app

import (
	"context"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshfssvc "cnb.cool/liumou178/GoPanel/internal/service/sshfs"
)

// sshfsBootDelay 开机检查延迟：等本机网络与 DNS 就绪
const sshfsBootDelay = 15 * time.Second

// bootSSHFSMounts 启动后台开机检查（不阻塞面板启动）
func bootSSHFSMounts() {
	go func() {
		time.Sleep(sshfsBootDelay)
		for _, line := range sshfssvc.Svc.BootCheckAll(context.Background()) {
			logger.Info(`SSHFS 开机检查`, zap.String(`result`, line))
		}
	}()
}
