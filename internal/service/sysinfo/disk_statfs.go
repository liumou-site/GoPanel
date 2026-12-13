//go:build !windows

// disk_statfs.go 通过 /proc/mounts + syscall.Statfs 采集挂载点容量（Linux）。
package sysinfo

import (
	"fmt"
	"syscall"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// diskFsKey 返回挂载点所在文件系统的唯一标识。
//
// 同一块物理磁盘可能同时以 /dev/vdb 和 Docker overlay 两种形态出现在
// df 中，设备名不同但 Fsid 相同；按 Fsid 去重才能避免容量被重复累加。
func diskFsKey(path string) string {
	var buf syscall.Statfs_t
	if err := syscall.Statfs(path, &buf); err != nil {
		return ``
	}
	return fmt.Sprintf(`%d:%d`, buf.Fsid.X__val[0], buf.Fsid.X__val[1])
}

// diskQuery 磁盘容量查询依赖（便于单元测试注入桩实现）
type diskQuery struct {
	Statfs func(path string, buf *syscall.Statfs_t) error // statfs 系统调用
	List   func() []Disk                                  // 列出挂载点
}

// defaultDiskQuery 生产实现：syscall.Statfs 读取挂载点容量
func defaultDiskQuery() *diskQuery {
	return &diskQuery{
		Statfs: syscall.Statfs,
		List:   listMounts,
	}
}

// statfsDisks 通过 /proc/mounts + Statfs 采集各挂载点容量
func statfsDisks(q *diskQuery) []Disk {
	if q == nil {
		q = defaultDiskQuery()
	}
	seen := map[string]bool{}
	result := make([]Disk, 0, 8)
	for _, mount := range q.List() {
		if seen[mount.Mount] {
			continue
		}
		seen[mount.Mount] = true
		disk, ok := statfsUsage(q, mount)
		if !ok {
			continue
		}
		result = append(result, disk)
	}
	return result
}

// statfsUsage 查询单个挂载点的容量（失败时返回 ok=false）
func statfsUsage(q *diskQuery, mount Disk) (Disk, bool) {
	var buf syscall.Statfs_t
	if err := q.Statfs(mount.Mount, &buf); err != nil {
		return Disk{}, false
	}
	// 块大小与块数相乘得到总容量（Bavail 为普通用户可用块数）
	// ⚠️ Bsize 在 64 位平台是 int64、32 位平台（arm/386）是 int32，
	//    用 ToUint64FromSigned 才能一次适配三条交叉编译线
	blockSize := util.ToUint64FromSigned(buf.Bsize)
	total := buf.Blocks * blockSize
	if total == 0 {
		return Disk{}, false
	}
	free := buf.Bavail * blockSize
	used := total - buf.Bfree*blockSize
	mount.Total = total
	mount.Used = used
	mount.Free = free
	mount.Percent = percent(used, total)
	mount.Available = true
	return mount, true
}
