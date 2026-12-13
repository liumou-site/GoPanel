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
