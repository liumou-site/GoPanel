//go:build !windows

// disk_space_unix.go 剩余空间采集（Linux / macOS）：syscall.Statfs。
//
// 只取 Bavail（普通用户可用块数）而不是 Bfree：升级是面板进程（多数部署下
// 非 root）写盘，root 保留的那部分块在 ENOSPC 面前并不存在。
package upgrade

import (
	"fmt"
	"syscall"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// freeDiskSpace 返回 path 所在文件系统的可用空间（字节）
func freeDiskSpace(path string) (int64, error) {
	var buf syscall.Statfs_t
	if err := syscall.Statfs(path, &buf); err != nil {
		return 0, err
	}
	// 块大小与可用块数的宽度随平台而变：Linux 的 Bsize 是 int64 / int32，
	// darwin 是 uint32，直接转 uint64 才能一次适配三条交叉编译线
	// （与 sysinfo/disk_statfs.go 的算法一致，只是不做有符号处理——块大小恒为正）
	// #nosec G115 -- 文件系统块大小恒为正（Statfs 语义），int64→uint64 不会溢出
	blockSize := uint64(buf.Bsize)
	if blockSize == 0 {
		return 0, fmt.Errorf(`无法解析文件系统块大小`)
	}
	return util.ToInt64FromUint64(uint64(buf.Bavail) * blockSize), nil
}
