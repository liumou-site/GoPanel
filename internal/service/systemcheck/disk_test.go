package systemcheck

import (
	"strings"
	"testing"
)

// fixedStatfs 让 probe 对指定挂载点返回固定块数。
func fixedStatfs(p *probe, stat *fsStat) *probe {
	p.Statfs = func(string) (*fsStat, error) { return stat, nil }
	return p
}

func TestCapacityItemLevels(t *testing.T) {
	const gib = uint64(1) << 30
	// 100GiB 总量：75% → ok / 85% → warning / 95% → error
	cases := []struct {
		usedPercent int
		want        string
	}{
		{50, LevelOK},
		{85, LevelWarning},
		{95, LevelError},
	}
	for _, c := range cases {
		blocks := uint64(100 * 1024)
		used := blocks * uint64(c.usedPercent) / 100
		stat := &fsStat{BlockSize: gib / 1024, Blocks: blocks, BlocksFree: blocks - used, BlocksAvail: blocks - used}
		item := capacityItem(mountEntry{Device: `/dev/vdb1`, Path: `/data`, FSType: `xfs`}, stat)
		if strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`使用率 %d%% 期望 %s，实际 %s（%s）`, c.usedPercent, c.want, item.Level, item.Title)
		}
	}
}

func TestCapacityItemLowFreeBytesWarns(t *testing.T) {
	// 容量有 20GiB、使用率仅 50%，但可用余量低于 1GiB：百分比宽松也要提醒
	stat := &fsStat{BlockSize: 1024, Blocks: 20 * 1024 * 1024, BlocksFree: 10 * 1024 * 1024, BlocksAvail: 512 * 1024}
	item := capacityItem(mountEntry{Device: `/dev/vdb1`, Path: `/data`, FSType: `ext4`}, stat)
	if strings.Compare(item.Level, LevelWarning) != 0 {
		t.Fatalf(`剩余不足 1GiB 应 warning，实际 %s`, item.Level)
	}
}

func TestInodeItemSkippedWithoutFiles(t *testing.T) {
	stat := &fsStat{BlockSize: 4096, Blocks: 1000, Files: 0}
	if item := inodeItem(mountEntry{Path: `/data`, FSType: `xfs`}, stat); item != nil {
		t.Fatalf(`Files 为 0 时应跳过 inode 判定，实际 %+v`, item)
	}
}

func TestInodeItemLevels(t *testing.T) {
	cases := []struct {
		usedPercent uint64
		want        string
	}{
		{40, LevelOK},
		{85, LevelWarning},
		{97, LevelError},
	}
	for _, c := range cases {
		stat := &fsStat{Files: 1000, FilesFree: 1000 - c.usedPercent*10}
		item := inodeItem(mountEntry{Path: `/var`, FSType: `ext4`}, stat)
		if item == nil || strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`inode 使用率 %d%% 期望 %s，实际 %+v`, c.usedPercent, c.want, item)
		}
	}
}

func TestCheckDiskSkipsPseudoFilesystems(t *testing.T) {
	p := fixedStatfs(fakeProbe(nil), &fsStat{BlockSize: 4096, Blocks: 1000, BlocksFree: 500, BlocksAvail: 500})
	mounts := []mountEntry{
		{Device: `proc`, Source: `proc`, Path: `/proc`, FSType: `proc`},
		{Device: `tmpfs`, Source: `tmpfs`, Path: `/run`, FSType: `tmpfs`},
	}
	if items := checkDisk(p, mounts); len(items) != 0 {
		t.Fatalf(`虚拟文件系统不应产生容量体检项，实际 %d 条`, len(items))
	}
}

func TestCheckDiskSkipsPVEMounts(t *testing.T) {
	// PVE 上 /etc/pve（pmxcfs 只有百来 MiB）与 /var/lib/lxcfs、/var/lib/vz
	// 用数据盘阈值判永远是「容量偏紧」，应跳过
	p := withPVE(fakeProbe(nil))
	p.Statfs = func(string) (*fsStat, error) {
		return &fsStat{BlockSize: 1024, Blocks: 128 * 1024, BlocksFree: 104 * 1024, BlocksAvail: 104 * 1024}, nil
	}
	mounts := []mountEntry{
		{Device: `/dev/fuse`, Source: `/dev/fuse`, Path: `/etc/pve`, FSType: `fuse`},
		{Device: `lxcfs`, Source: `lxcfs`, Path: `/var/lib/lxcfs`, FSType: `fuse`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/var/lib/vz`, FSType: `ext4`},
	}
	if items := checkDisk(p, mounts); len(items) != 0 {
		t.Fatalf(`PVE 特殊挂载不应产生容量体检项，实际 %d 条: %+v`, len(items), items[0])
	}
}

func TestCheckDiskSkipsZeroCapacityFilesystem(t *testing.T) {
	// 不报告容量的文件系统（statfs 全 0）：百分比与余量都算不出结论，别报「已用 0.0/0」
	p := fixedStatfs(fakeProbe(nil), &fsStat{BlockSize: 4096, Blocks: 0, BlocksFree: 0, BlocksAvail: 0})
	mounts := []mountEntry{{Device: `lxcfs`, Source: `lxcfs`, Path: `/var/lib/lxcfs`, FSType: `fuse`}}
	if items := checkDisk(p, mounts); len(items) != 0 {
		t.Fatalf(`0 容量文件系统不应产生容量体检项，实际 %d 条: %+v`, len(items), items[0])
	}
}

func TestCheckDiskDedupesMountPoints(t *testing.T) {
	p := fixedStatfs(fakeProbe(nil), &fsStat{
		BlockSize: 1024, Blocks: 20 * 1024 * 1024, BlocksFree: 10 * 1024 * 1024, BlocksAvail: 10 * 1024 * 1024,
		Files: 100, FilesFree: 90,
	})
	mounts := []mountEntry{
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `ext4`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data/`, FSType: `ext4`},
	}
	items := checkDisk(p, mounts)
	if len(items) != 2 { // 容量 + inode 各一条
		t.Fatalf(`同一挂载点重复出现应合并，实际 %d 条`, len(items))
	}
}
