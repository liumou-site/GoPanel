//go:build !windows

package sysinfo

import "testing"

const sampleMountInfo = `36 35 98:0 / / rw,noatime shared:1 - ext4 /dev/vda1 rw
90 36 0:58 / /var/lib/docker/overlay2/abc/merged rw,relatime - overlay overlay rw,lowerdir=/var/lib/docker/overlay2/l1:/var/lib/docker/overlay2/l2,upperdir=/var/lib/docker/overlay2/abc/diff,workdir=/var/lib/docker/overlay2/abc/work
91 36 0:59 / /mnt/data\040disk rw - ext4 /dev/vdb1 rw
`

func TestParseMountInfoOverlay(t *testing.T) {
	entries := parseMountInfo(sampleMountInfo)
	if len(entries) != 3 {
		t.Fatalf(`应解析出 3 条挂载记录，实际 %d：%+v`, len(entries), entries)
	}
	ovl := entries[1]
	if ovl.FSType != `overlay` || ovl.MountPoint != `/var/lib/docker/overlay2/abc/merged` {
		t.Fatalf(`overlay 记录解析错误：%+v`, ovl)
	}
	if ovl.UpperDir != `/var/lib/docker/overlay2/abc/diff` {
		t.Fatalf(`upperdir 解析错误：%q`, ovl.UpperDir)
	}
	if len(ovl.LowerDirs) != 2 || ovl.LowerDirs[0] != `/var/lib/docker/overlay2/l1` || ovl.LowerDirs[1] != `/var/lib/docker/overlay2/l2` {
		t.Fatalf(`lowerdir 解析错误：%+v`, ovl.LowerDirs)
	}
	if entries[2].MountPoint != `/mnt/data disk` {
		t.Fatalf(`挂载点八进制转义应还原，实际 %q`, entries[2].MountPoint)
	}
}

func TestOverlayBackingCandidates(t *testing.T) {
	entries := parseMountInfo(sampleMountInfo)
	candidates := overlayBackingCandidates(entries, `/var/lib/docker/overlay2/abc/merged`)
	if len(candidates) != 3 {
		t.Fatalf(`应返回 upperdir + 两个 lowerdir 候选，实际 %v`, candidates)
	}
	if candidates[0] != `/var/lib/docker/overlay2/abc/diff` {
		t.Fatalf(`应优先使用 upperdir，实际 %q`, candidates[0])
	}
	if got := overlayBackingCandidates(entries, `/`); len(got) != 0 {
		t.Fatalf(`非 overlay 挂载不应返回底层候选，实际 %v`, got)
	}
}
