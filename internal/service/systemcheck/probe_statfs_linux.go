//go:build linux

// probe_statfs_linux.go statfs 系统调用的 Linux 实现。
package systemcheck

import "syscall"

// statfsPath 调用 statfs 并把平台相关的字段宽度统一成 uint64。
//
// Bsize 在 64 位平台是 int64、32 位平台（arm/386）是 int32，
// 一律经有符号转无符号，避免三条交叉编译线各写一份。
func statfsPath(path string) (*fsStat, error) {
	var buf syscall.Statfs_t
	if err := syscall.Statfs(path, &buf); err != nil {
		return nil, err
	}
	return &fsStat{
		BlockSize:   toUint64(buf.Bsize),
		Blocks:      toUint64(buf.Blocks),
		BlocksFree:  toUint64(buf.Bfree),
		BlocksAvail: toUint64(buf.Bavail),
		Files:       toUint64(buf.Files),
		FilesFree:   toUint64(buf.Ffree),
	}, nil
}

// toUint64 把各平台宽度不一的块计数字段统一成 uint64。
func toUint64[T ~int32 | ~int64 | ~uint32 | ~uint64](v T) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v)
}
