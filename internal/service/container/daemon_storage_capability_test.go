// daemon_storage_capability_test.go 存储驱动与文件系统的匹配判断单测。
//
// 核心断言只有一条：**ext4 上不出现 btrfs / zfs**。因此用例全部注入固定
// 挂载表（withMounts），不依赖宿主机恰好在用什么文件系统 —— 那种用例
// 换台机器就会红，也证明不了任何事。
package container

import (
	"strings"
	"testing"
)

// withMounts 用给定挂载表内容替换读取入口（测试结束自动还原）。
func withMounts(t *testing.T, content string) {
	t.Helper()
	origin := readMountsRaw
	readMountsRaw = func() ([]byte, error) { return []byte(content), nil }
	t.Cleanup(func() { readMountsRaw = origin })
}

// withEmptyMounts 注入空挂载表：探测不到文件系统，只验证与文件系统无关的判断。
func withEmptyMounts(t *testing.T, fn func()) {
	t.Helper()
	withMounts(t, "")
	fn()
}

// ext4Mounts 数据目录在独立的 ext4 分区上（最常见的一种现场）
// ext4Mounts 数据目录在独立 ext4 分区上的挂载表（最常见的一种现场）
const ext4Mounts = `overlay / overlay rw,relatime 0 0
proc /proc proc rw 0 0
/dev/vdb1 /data ext4 rw,relatime 0 0
`

// TestDataRootFilesystemMatchesLongestMount 数据目录应匹配**最长前缀**的挂载点。
//
// /data/docker 同时落在 / 与 /data 之下，只有取最长的那个才说得对
// 「数据到底在哪个分区上」—— 取错这一处，后面的驱动候选就会整体错位。
func TestDataRootFilesystemMatchesLongestMount(t *testing.T) {
	mounts := parseMounts(ext4Mounts)
	fsType, mountPoint := dataRootFilesystemFrom(`/data/docker`, mounts)
	if strings.Compare(fsType, fsExt4) != 0 || strings.Compare(mountPoint, `/data`) != 0 {
		t.Fatalf("fsType=%q mountPoint=%q，期望 ext4 / /data", fsType, mountPoint)
	}
}

// TestDataRootFilesystemPathBoundary 按路径段比较，避免 /data 匹配上 /database。
func TestDataRootFilesystemPathBoundary(t *testing.T) {
	mounts := parseMounts("overlay / overlay rw 0 0\n/dev/vdb1 /data ext4 rw 0 0\n")
	if _, mountPoint := dataRootFilesystemFrom(`/database`, mounts); strings.Compare(mountPoint, `/`) != 0 {
		t.Fatalf("mountPoint=%q，期望回落到 /（/data 不该匹配 /database）", mountPoint)
	}
}

// TestDataRootFilesystemUnknown 挂载表读不到时不下结论。
func TestDataRootFilesystemUnknown(t *testing.T) {
	if fsType, _ := dataRootFilesystemFrom(`/var/lib/docker`, nil); strings.Compare(fsType, fsUnknown) != 0 {
		t.Fatalf("无挂载表时应返回未知，实际 %q", fsType)
	}
}

// TestSupportedDriversOnExt4 非 CoW 文件系统上只给 overlay2 系列 —— 这是本次改动的要害：
// ext4 上不该出现 btrfs / zfs 这两个「选了就起不来」的选项。
func TestSupportedDriversOnExt4(t *testing.T) {
	for _, fs := range []string{fsExt4, fsExt3, fsXFS, fsF2FS, fsTmpfs} {
		names := sortedDriverNames(supportedDriversOn(fs))
		if contains(strings.Join(names, `,`), `btrfs`) || contains(strings.Join(names, `,`), `zfs`) {
			t.Fatalf("%s 上不应出现 btrfs / zfs 候选: %v", fs, names)
		}
		if len(names) == 0 || strings.Compare(names[0], `fuse-overlayfs`) != 0 && !contains(strings.Join(names, `,`), `overlay2`) {
			t.Fatalf("%s 上应保留 overlay2 候选: %v", fs, names)
		}
	}
}

// TestSupportedDriversOnBtrfs btrfs 上 btrfs 驱动才出现，且 overlay2 仍排第一。
func TestSupportedDriversOnBtrfs(t *testing.T) {
	candidates := supportedDriversOn(fsBtrfs)
	names := strings.Join(sortedDriverNames(candidates), `,`)
	if !contains(names, `btrfs`) {
		t.Fatalf("btrfs 上应出现 btrfs 候选: %s", names)
	}
	if contains(names, `zfs`) {
		t.Fatalf("btrfs 上不该出现 zfs 候选: %s", names)
	}
	if !candidates[0].Recommended || strings.Compare(candidates[0].Name, `overlay2`) != 0 {
		t.Fatalf("推荐项应为 overlay2，实际 %+v", candidates[0])
	}
}

// TestSupportedDriversOnZFS zfs 上只多出 zfs 一个候选。
func TestSupportedDriversOnZFS(t *testing.T) {
	names := strings.Join(sortedDriverNames(supportedDriversOn(fsZFS)), `,`)
	if !contains(names, `zfs`) || contains(names, `btrfs`) {
		t.Fatalf("zfs 上的候选应为 overlay2 / zfs / vfs，实际 %s", names)
	}
}

// TestDriverSupportedOn 驱动与文件系统的匹配判断。
func TestDriverSupportedOn(t *testing.T) {
	if !driverSupportedOn(`overlay2`, fsExt4) {
		t.Fatal("ext4 上 overlay2 必须可用")
	}
	if driverSupportedOn(`btrfs`, fsExt4) {
		t.Fatal("ext4 上 btrfs 必须判为不可用")
	}
	if !driverSupportedOn(`btrfs`, fsBtrfs) {
		t.Fatal("btrfs 上 btrfs 可用")
	}
	// 文件系统未知时一律放行：没有依据就不拦
	if !driverSupportedOn(`btrfs`, fsUnknown) || !driverSupportedOn(``, fsExt4) {
		t.Fatal("文件系统未知或驱动为空时应放行")
	}
}

// TestValidateStorageDriverOnExt4 写盘前的拦截：ext4 上选 btrfs 要说清原因。
func TestValidateStorageDriverOnExt4(t *testing.T) {
	withMounts(t, ext4Mounts)
	if err := validateStorageDriverOn(`overlay2`, `/data/docker`); err != nil {
		t.Fatalf("ext4 上 overlay2 应放行: %v", err)
	}
	err := validateStorageDriverOn(`btrfs`, `/data/docker`)
	if err == nil {
		t.Fatal("ext4 上 btrfs 必须被拦下")
	}
	for _, want := range []string{`btrfs`, `ext4`, `/data`} {
		if !contains(err.Error(), want) {
			t.Fatalf("报错应说明 %q，实际: %v", want, err)
		}
	}
}

// TestStorageCapabilityFromExt4 下发给界面的能力结论：候选里没有 btrfs / zfs。
func TestStorageCapabilityFromExt4(t *testing.T) {
	capability := storageCapabilityFrom(`/data/docker`, parseMounts(ext4Mounts))
	if !capability.Detected || strings.Compare(capability.Filesystem, fsExt4) != 0 || strings.Compare(capability.MountPoint, `/data`) != 0 {
		t.Fatalf("探测结论不对: %+v", capability)
	}
	names := strings.Join(sortedDriverNames(capability.Supported), `,`)
	if contains(names, `btrfs`) || contains(names, `zfs`) {
		t.Fatalf("ext4 上候选不应含 btrfs / zfs: %s", names)
	}
	if strings.Compare(capability.Note, ``) == 0 {
		t.Fatal("应给出探测说明（数据目录在哪个文件系统上）")
	}
}

// TestStorageCapabilityUnknownFilesystem 探测不到时留空候选并说明，不猜文件系统。
func TestStorageCapabilityUnknownFilesystem(t *testing.T) {
	capability := storageCapabilityFrom(`/var/lib/docker`, nil)
	if capability.Detected || len(capability.Supported) != 0 {
		t.Fatalf("探测不到文件系统时不应给出候选: %+v", capability)
	}
	if strings.Compare(capability.Note, ``) == 0 {
		t.Fatal("应说明为何没有收窄候选")
	}
}

// TestDataRootForProbe 探测目录的选择顺序：配置 → 运行时 → Docker 默认。
func TestDataRootForProbe(t *testing.T) {
	if got := dataRootForProbe(&DaemonConfig{DataRoot: `/data/docker`}, `/var/lib/docker`); strings.Compare(got, `/data/docker`) != 0 {
		t.Fatalf("应优先用配置的 data-root，实际 %q", got)
	}
	if got := dataRootForProbe(&DaemonConfig{DataRoot: ` `}, `/data/docker`); strings.Compare(got, `/data/docker`) != 0 {
		t.Fatalf("配置为空时应回落到运行时目录，实际 %q", got)
	}
	if got := dataRootForProbe(nil, ``); strings.Compare(got, defaultDataRoot) != 0 {
		t.Fatalf("都没有时应回落 Docker 默认目录，实际 %q", got)
	}
}
