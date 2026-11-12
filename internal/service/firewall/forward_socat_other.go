//go:build !linux

// forward_socat_other.go socat 转发引擎在非 Linux 平台的占位实现。
//
// socat 转发的进程管理依赖 syscall.Setsid / Kill（Linux 专属）；目标部署
// 环境为 Linux，非 Linux 平台仅保证编译通过并在操作时返回明确错误。
package firewall

import (
	"fmt"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// socatForwardUnsupported 非 Linux 平台的统一错误。
var socatForwardUnsupported = fmt.Errorf(`socat 端口转发仅支持 Linux 平台`)

// startSocat 非 Linux 平台占位：拒绝启动。
func (s *ForwardService) startSocat(m *firewalldata.PortForwardRecord) (int, error) {
	return 0, socatForwardUnsupported
}

// stopSocat 非 Linux 平台占位：无进程可停，直接成功。
func (s *ForwardService) stopSocat(pid int) error {
	return nil
}

// socatAlive 非 Linux 平台占位：无进程管理，恒为未运行。
func socatAlive(pid int) bool {
	return false
}
