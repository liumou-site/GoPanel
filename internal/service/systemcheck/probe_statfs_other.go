//go:build !linux

// probe_statfs_other.go statfs 在非 Linux 平台的占位：目标部署环境为 Linux，
// 非 Linux 开发机仅保证编译通过（磁盘体检项拿到错误按无法采集处理）。
package systemcheck

import "errors"

// statfsPath 非 Linux 占位：syscall.Statfs 不存在，返回明确错误。
func statfsPath(path string) (*fsStat, error) {
	return nil, errors.New(`statfs 仅支持 Linux 平台`)
}
