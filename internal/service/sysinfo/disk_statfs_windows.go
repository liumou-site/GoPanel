//go:build windows

// disk_statfs_windows.go Statfs 的 Windows 占位实现（本系统目标环境为 Linux）。
package sysinfo

import "errors"

var errNotSupported = errors.New("statfs not supported on windows")

// diskQuery 磁盘容量查询依赖（Windows 上仅保留 df 路径）
type diskQuery struct {
	Statfs func(path string, buf *statfsStub) error // statfs 占位（Windows 不可用）
	List   func() []Disk                            // 列出挂载点
}

// statfsStub Windows 上 syscall.Statfs_t 的占位类型
type statfsStub struct{}

// defaultDiskQuery Windows 占位：Statfs 不可用，返回失败。
func defaultDiskQuery() *diskQuery {
	return &diskQuery{
		Statfs: func(string, *statfsStub) error { return errNotSupported },
		List:   listMounts,
	}
}

// statfsDisks Windows 占位：直接返回空（磁盘信息走 df）。
func statfsDisks(q *diskQuery) []Disk {
	return nil
}

// statfsUsage Windows 占位：返回不可用。
func statfsUsage(q *diskQuery, mount Disk) (Disk, bool) {
	return Disk{}, false
}
