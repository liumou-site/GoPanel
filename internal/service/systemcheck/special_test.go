package systemcheck

import (
	"errors"
	"strings"
	"testing"
)

// specialProbe 构造一个带 fstab / ESP 目录 / statfs 的 probe。
func specialProbe(mounts []mountEntry, fstab string, dirs map[string][]string, stat *fsStat) *probe {
	p := fixedStatfs(fakeProbe(mounts), stat)
	p = withFstab(p, fstab)
	p.ReadDir = func(path string) ([]string, error) {
		if names, ok := dirs[path]; ok {
			return names, nil
		}
		return nil, errors.New(`not found`)
	}
	return p
}

// smallStat 构造一块 totalBytes 大小、已用 usedPercent% 的分区。
func smallStat(totalBytes int64, usedPercent int) *fsStat {
	const blockSize = uint64(4096)
	blocks := uint64(totalBytes) / blockSize
	used := blocks * uint64(usedPercent) / 100
	return &fsStat{BlockSize: blockSize, Blocks: blocks, BlocksFree: blocks - used, BlocksAvail: blocks - used}
}

func TestClassifySpecial(t *testing.T) {
	cases := []struct {
		mount  string
		fsType string
		kind   string // 空表示「不是特殊分区」
	}{
		{`/boot`, `ext4`, `boot`},
		{`/boot/`, `xfs`, `boot`},
		{`/boot/efi`, `vfat`, `efi`},
		{`/boot/EFI`, `vfat`, `efi`},
		{`/efi`, `vfat`, `efi`},
		{`/boot`, `vfat`, `efi`},     // arch 式布局：ESP 直接挂 /boot
		{`/`, `ext4`, ``},            // 根分区走通用阈值
		{`/data`, `xfs`, ``},         // 数据盘走通用阈值
		{`/bootbackup`, `ext4`, ``},  // 前缀相同但不是 /boot
		{`/boot/loader`, `ext4`, ``}, // /boot 的子目录不是独立分区
	}
	for _, c := range cases {
		part, ok := classifySpecial(mountEntry{Path: c.mount, FSType: c.fsType})
		if strings.Compare(c.kind, ``) == 0 {
			if ok {
				t.Fatalf(`%s（%s）不应被判为特殊分区，实际 %+v`, c.mount, c.fsType, part)
			}
			continue
		}
		if !ok || strings.Compare(part.Kind, c.kind) != 0 {
			t.Fatalf(`%s（%s）期望 %s，实际 ok=%v part=%+v`, c.mount, c.fsType, c.kind, ok, part)
		}
	}
}

func TestClassifySpecialArchLayout(t *testing.T) {
	// arch 式布局：ESP（vfat）直接挂在 /boot，按 ESP 处理（清理动作是固件残留）
	part, ok := classifySpecial(mountEntry{Path: `/boot`, FSType: `vfat`})
	if !ok || strings.Compare(part.Kind, `efi`) != 0 {
		t.Fatalf(`/boot 上的 vfat 应按 ESP 判定，实际 ok=%v part=%+v`, ok, part)
	}
	// 同一路径若是 ext4，则按 /boot 处理
	part, ok = classifySpecial(mountEntry{Path: `/boot`, FSType: `ext4`})
	if !ok || strings.Compare(part.Kind, `boot`) != 0 {
		t.Fatalf(`/boot 上的 ext4 应按 /boot 判定，实际 ok=%v part=%+v`, ok, part)
	}
	// /boot 下的非 vfat 子挂载不是特殊分区
	if _, ok := classifySpecial(mountEntry{Path: `/boot/grub2`, FSType: `ext4`}); ok {
		t.Fatal(`/boot/grub2（ext4）不应被判为特殊分区`)
	}
}

func TestSpecialCapacityUsesOwnThreshold(t *testing.T) {
	// 512 MiB 的 ESP 用掉 78%：按通用阈值（80%）本应判 ok，特殊分区要提前提醒
	stat := smallStat(512<<20, 78)
	part := specialPartition{Mount: `/boot/efi`, FSType: `vfat`, Kind: `efi`}
	item := specialCapacityItem(mountEntry{Device: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`}, part, specFor(part), stat)
	if strings.Compare(item.Level, LevelWarning) != 0 {
		t.Fatalf(`ESP 78%% 应判 warning，实际 %s（%s）`, item.Level, item.Title)
	}
	if strings.Compare(item.Category, CategoryBoot) != 0 {
		t.Fatalf(`ESP 容量项类别应为 %s，实际 %s`, CategoryBoot, item.Category)
	}
}

func TestSpecialCapacityErrorWhenNearlyFull(t *testing.T) {
	stat := smallStat(512<<20, 93)
	for _, part := range []specialPartition{
		{Mount: `/boot/efi`, FSType: `vfat`, Kind: `efi`},
		{Mount: `/boot`, FSType: `ext4`, Kind: `boot`},
	} {
		item := specialCapacityItem(mountEntry{Device: `/dev/vda1`, Path: part.Mount, FSType: part.FSType}, part, specFor(part), stat)
		if strings.Compare(item.Level, LevelError) != 0 {
			t.Fatalf(`%s 93%% 应判 error，实际 %s`, part.Mount, item.Level)
		}
		if strings.Compare(item.Advice, ``) == 0 {
			t.Fatalf(`%s 判 error 时必须给出处理建议`, part.Mount)
		}
	}
}

func TestSpecialCapacitySmallFreeBytes(t *testing.T) {
	// 1 GiB 的 /boot 用了 50%，但只剩 3 MiB：装不下内核，必须提醒
	const blockSize = uint64(4096)
	blocks := uint64(1<<30) / blockSize
	stat := &fsStat{BlockSize: blockSize, Blocks: blocks, BlocksFree: blocks / 2, BlocksAvail: (3 << 20) / blockSize}
	part := specialPartition{Mount: `/boot`, FSType: `ext4`, Kind: `boot`}
	item := specialCapacityItem(mountEntry{Device: `/dev/vda1`, Path: `/boot`, FSType: `ext4`}, part, specFor(part), stat)
	if strings.Compare(item.Level, LevelWarning) != 0 && strings.Compare(item.Level, LevelError) != 0 {
		t.Fatalf(`/boot 剩余 3MiB 应提醒，实际 %s`, item.Level)
	}
}

func TestSpecialCapacityBootKernelRoomInfo(t *testing.T) {
	// /boot 用 20%，但只剩 64 MiB：装不下一份新内核，给 info 级提示而不判 warning
	const blockSize = uint64(4096)
	blocks := uint64(2<<30) / blockSize
	stat := &fsStat{BlockSize: blockSize, Blocks: blocks, BlocksFree: blocks * 8 / 10, BlocksAvail: (64 << 20) / blockSize}
	part := specialPartition{Mount: `/boot`, FSType: `ext4`, Kind: `boot`}
	item := specialCapacityItem(mountEntry{Device: `/dev/vda1`, Path: `/boot`, FSType: `ext4`}, part, specFor(part), stat)
	if strings.Compare(item.Level, LevelInfo) != 0 {
		t.Fatalf(`/boot 余量装不下内核应给 info，实际 %s（%s）`, item.Level, item.Detail)
	}
}

func TestESPUmaskWarning(t *testing.T) {
	part := specialPartition{Mount: `/boot/efi`, FSType: `vfat`, Kind: `efi`}
	entries := parseFstab(`UUID=A1B2-3C4D	/boot/efi	vfat	defaults	0	1
`)
	items := specialOptionItems(mountEntry{Device: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`}, part, entries)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelWarning) != 0 {
		t.Fatalf(`ESP 缺 umask 应报 warning，实际 %+v`, items)
	}
	// 已有 umask 不报警
	entries = parseFstab(`UUID=A1B2-3C4D /boot/efi vfat umask=0077 0 1
`)
	if items := specialOptionItems(mountEntry{Device: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`}, part, entries); len(items) != 0 {
		t.Fatalf(`已有 umask 不应报警，实际 %+v`, items)
	}
}

func TestBootNoexecWarning(t *testing.T) {
	part := specialPartition{Mount: `/boot`, FSType: `ext4`, Kind: `boot`}
	entries := parseFstab(`UUID=BOOT /boot ext4 defaults,noexec 0 2
`)
	items := specialOptionItems(mountEntry{Device: `/dev/vda1`, Path: `/boot`, FSType: `ext4`}, part, entries)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelWarning) != 0 {
		t.Fatalf(`/boot 挂 noexec 应报 warning，实际 %+v`, items)
	}
}

func TestSpecialOptionSkipsWhenFstabMissingEntry(t *testing.T) {
	// fstab 里没有该挂载点：由 checkFstab 报「未写入 fstab」，这里不重复
	part := specialPartition{Mount: `/boot/efi`, FSType: `vfat`, Kind: `efi`}
	if items := specialOptionItems(mountEntry{Device: `/dev/vda2`, Path: `/boot/efi`}, part, parseFstab(`UUID=root / ext4 defaults 0 1
`)); len(items) != 0 {
		t.Fatalf(`fstab 无对应条目时不应重复报问题，实际 %+v`, items)
	}
}

func TestESPKeyItems(t *testing.T) {
	mounts := []mountEntry{{Device: `/dev/vda2`, Source: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`}}
	p := specialProbe(mounts, ``, map[string][]string{`/boot/efi/EFI`: {`BOOT`, `ubuntu`}}, smallStat(512<<20, 10))
	items := espKeyItems(p, mounts)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelOK) != 0 {
		t.Fatalf(`ESP 有引导目录应判 ok，实际 %+v`, items)
	}

	p = specialProbe(mounts, ``, map[string][]string{}, smallStat(512<<20, 10))
	items = espKeyItems(p, mounts)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelInfo) != 0 {
		t.Fatalf(`ESP 无 EFI 目录应给 info 提示，实际 %+v`, items)
	}
}

func TestCheckDiskSkipsSpecialPartitions(t *testing.T) {
	// /boot 不该出现在通用容量判定里（否则会出现两条互相矛盾的容量结论）
	p := fixedStatfs(fakeProbe(nil), smallStat(512<<20, 50))
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/boot`, FSType: `ext4`},
		{Device: `/dev/vda2`, Source: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`},
	}
	for _, item := range checkDisk(p, mounts) {
		if strings.Compare(item.Category, CategoryDisk) == 0 || strings.Compare(item.Category, CategoryInode) == 0 {
			t.Fatalf(`特殊分区不应进入通用容量判定，实际 %+v`, item)
		}
	}
}

func TestCheckSpecialEndToEnd(t *testing.T) {
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vda2`, Source: `/dev/vda2`, Path: `/boot/efi`, FSType: `vfat`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`},
	}
	p := specialProbe(mounts,
		`UUID=root / ext4 defaults 0 1
UUID=A1B2 /boot/efi vfat defaults 0 1
UUID=data /data xfs defaults 0 2
`,
		map[string][]string{`/boot/efi/EFI`: {`BOOT`}},
		smallStat(512<<20, 85))
	items := checkSpecial(p)

	// 只处理 ESP：容量 warning + 缺 umask 的 warning + 引导目录 ok，共 3 条
	if len(items) != 3 {
		t.Fatalf(`期望 3 条 ESP 体检项，实际 %d 条：%+v`, len(items), items)
	}
	titles := map[string]bool{}
	for _, item := range items {
		if strings.Compare(item.Target, `/boot/efi`) != 0 {
			t.Fatalf(`不应把普通分区当特殊分区，实际 %+v`, item)
		}
		if strings.Compare(item.Category, CategoryBoot) != 0 {
			t.Fatalf(`ESP 体检项类别应为 %s，实际 %s`, CategoryBoot, item.Category)
		}
		titles[item.Title] = true
	}
	for _, want := range []string{
		`/boot/efi 容量使用 85.0%`,
		`ESP 挂载未限制访问权限（缺 umask=0077）`,
		`/boot/efi 引导目录正常`,
	} {
		if !titles[want] {
			t.Fatalf(`缺少体检项「%s」，实际：%+v`, want, titles)
		}
	}
}
