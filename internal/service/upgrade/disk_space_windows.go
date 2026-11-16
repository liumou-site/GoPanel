//go:build windows

// disk_space_windows.go 剩余空间采集的 Windows 占位实现。
//
// Windows 上 method() 恒为 manual（没有发布附件），在线升级不会发生；
// 这里只保证交叉编译通过，取数失败由 ensureDiskSpace 视为「不拦截」。
package upgrade

import "errors"

// errDiskSpaceUnsupported 当前平台不支持读取剩余空间
var errDiskSpaceUnsupported = errors.New(`当前平台不支持读取磁盘剩余空间`)

// freeDiskSpace Windows 占位：升级路径不会走到这里
func freeDiskSpace(string) (int64, error) {
	return 0, errDiskSpaceUnsupported
}
