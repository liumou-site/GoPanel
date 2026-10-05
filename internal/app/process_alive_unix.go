//go:build unix

// process_alive_unix.go Unix 平台的进程存活探测（kill -0：存在且可发信号）。
package app

import (
	"errors"
	"syscall"
)

// processAlive 探测进程是否存活：kill -0 仅校验不投递信号；
// EPERM（进程存在但属其他用户）同样视为存活。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
