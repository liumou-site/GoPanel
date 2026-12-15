package sysinfo

import (
	"testing"
)

// TestRefineDisksDedupOverlayByFsid 同一块磁盘的 /dev 设备与 Docker overlay
// Fsid 相同，只保留物理设备条目，避免首页磁盘总量翻倍。
func TestRefineDisksDedupOverlayByFsid(t *testing.T) {
	disks := []Disk{
		{Device: `/dev/vdb`, Mount: `/vdb`, FSType: `ext4`, Total: 100, Used: 60, Free: 40, Available: true},
		{Device: `overlay`, Mount: `/var/lib/docker/overlay2/abc/merged`, FSType: `overlay`, Total: 100, Used: 60, Free: 40, Available: true},
		{Device: `/dev/vda1`, Mount: `/boot`, FSType: `ext4`, Total: 20, Used: 5, Free: 15, Available: true},
	}
	roots := map[string]bool{`/vdb`: true, `/var/lib/docker/overlay2/abc/merged`: true, `/boot`: true}
	keys := map[string]string{
		`/vdb`:                                `same`,
		`/var/lib/docker/overlay2/abc/merged`: `same`,
		`/boot`:                               `boot`,
	}
	got := refineDisksWith(disks, roots, func(mount string) string { return keys[mount] })
	if len(got) != 2 {
		t.Fatalf(`去重后应保留 2 条磁盘，实际 %d：%+v`, len(got), got)
	}
	if got[0].Device != `/dev/vdb` {
		t.Fatalf(`同一文件系统应优先保留物理设备，实际 %q`, got[0].Device)
	}
	if got[0].Total != 100 {
		t.Fatalf(`/dev/vdb 容量应为 100，实际 %d`, got[0].Total)
	}
}

// TestRefineDisksKeepsOverlayWhenNoPhysicalDevice 面板运行在容器内时只有
// overlay，没有物理设备条目，仍应保留 overlay 作为磁盘展示。
func TestRefineDisksKeepsOverlayWhenNoPhysicalDevice(t *testing.T) {
	disks := []Disk{
		{Device: `overlay`, Mount: `/`, FSType: `overlay`, Total: 100, Used: 50, Free: 50, Available: true},
	}
	got := refineDisksWith(disks, map[string]bool{`/`: true}, func(string) string { return `overlay-fs` })
	if len(got) != 1 || got[0].Device != `overlay` {
		t.Fatalf(`仅有 overlay 时应保留，实际 %+v`, got)
	}
}

// TestRefineDisksMergesOverlayByCapacityWhenFsidDiffers 部分内核为每个
// overlay 挂载生成独立 Fsid：Fsid 去重失效时，仍应按相同的容量指纹把
// overlay 挂载归并到真实分区，避免首页磁盘总量按挂载次数放大。
func TestRefineDisksMergesOverlayByCapacityWhenFsidDiffers(t *testing.T) {
	disks := []Disk{
		{Device: `/dev/vda1`, Mount: `/`, FSType: `ext4`, Total: 60, Used: 20, Free: 40, Available: true},
		{Device: `overlay`, Mount: `/var/lib/docker/overlay2/a/merged`, FSType: `overlay`, Total: 60, Used: 20, Free: 40, Available: true},
		{Device: `overlay`, Mount: `/var/lib/docker/overlay2/b/merged`, FSType: `overlay`, Total: 60, Used: 20, Free: 40, Available: true},
		{Device: `/dev/vda2`, Mount: `/boot/efi`, FSType: `vfat`, Total: 1, Used: 0, Free: 1, Available: true},
	}
	roots := map[string]bool{
		`/`:                                 true,
		`/var/lib/docker/overlay2/a/merged`: true,
		`/var/lib/docker/overlay2/b/merged`: true,
		`/boot/efi`:                         true,
	}
	keys := map[string]string{
		`/`:                                 `root`,
		`/var/lib/docker/overlay2/a/merged`: `overlay-a`,
		`/var/lib/docker/overlay2/b/merged`: `overlay-b`,
		`/boot/efi`:                         `efi`,
	}
	got := refineDisksWith(disks, roots, func(mount string) string { return keys[mount] })
	if len(got) != 2 {
		t.Fatalf(`overlay 应按容量指纹并入真实分区，预期 2 条，实际 %d：%+v`, len(got), got)
	}
	if got[0].Mount != `/` || got[0].Device != `/dev/vda1` {
		t.Fatalf(`应保留真实分区 /，实际 %+v`, got[0])
	}
	if got[0].Total != 60 {
		t.Fatalf(`总量不应按挂载次数叠加，实际 %d`, got[0].Total)
	}
}

// TestRefineDisksKeepsPhysicalPartitionsWithSameCapacity 两块容量数据恰好
// 相同的物理分区不能被容量指纹误合并。
func TestRefineDisksKeepsPhysicalPartitionsWithSameCapacity(t *testing.T) {
	disks := []Disk{
		{Device: `/dev/vda1`, Mount: `/data1`, FSType: `ext4`, Total: 60, Used: 20, Free: 40, Available: true},
		{Device: `/dev/vdb1`, Mount: `/data2`, FSType: `ext4`, Total: 60, Used: 20, Free: 40, Available: true},
	}
	roots := map[string]bool{`/data1`: true, `/data2`: true}
	keys := map[string]string{`/data1`: `a`, `/data2`: `b`}
	got := refineDisksWith(disks, roots, func(mount string) string { return keys[mount] })
	if len(got) != 2 {
		t.Fatalf(`不同物理分区不应合并，预期 2 条，实际 %d：%+v`, len(got), got)
	}
}
