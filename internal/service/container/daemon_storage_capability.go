// daemon_storage_capability.go 存储驱动与「数据目录所在文件系统」的匹配判断。
//
// 为什么需要它：storage-driver 与别的配置项不同 —— 它能不能用，取决于
// **数据目录落在什么文件系统上**，而不是取决于用户想不想。ext4 上写 btrfs，
// dockerd 直接拒绝启动；overlay2 在 ext4 / xfs 上则是唯一正解。
//
// 因此这里做两件事：
//   - 探测宿主机上候选数据目录的文件系统类型（/proc/mounts + statfs）；
//   - 由文件系统推出**当前机器真正可用的驱动集合**，下发给界面。
//
// 界面据此只列出能用的驱动，用户不会看到一个选了就起不来的选项 ——
// 「风险冲突靠警告拦截」在这里没有意义：把不存在的选项摆出来，本身就是错。
package container

import (
	"os"
	"sort"
	"strings"
)

// 数据目录探测的常量与默认值。
const (
	// procMountsPath 挂载表（探测数据目录所在文件系统）
	procMountsPath = `/proc/mounts`
	// defaultDataRoot Docker 未配置 data-root 时实际使用的数据目录
	defaultDataRoot = `/var/lib/docker`
)

// 文件系统类型（按驱动支持矩阵命名取自 /proc/mounts 的 fstype 字段）。
const (
	fsExt4    = `ext4`
	fsExt3    = `ext3`
	fsExt2    = `ext2`
	fsXFS     = `xfs`
	fsBtrfs   = `btrfs`
	fsZFS     = `zfs`
	fsF2FS    = `f2fs`
	fsVFS     = `vfs`
	fsTmpfs   = `tmpfs`
	fsUnknown = ``
)

// storageDriverCandidate 一个可供选择的存储驱动。
type storageDriverCandidate struct {
	// Name 驱动名（写入 daemon.json 的原文）
	Name string `json:"name"`
	// Label 界面展示名
	Label string `json:"label"`
	// Recommended 是否为当前文件系统下的推荐项（界面默认高亮 / 排在最前）
	Recommended bool `json:"recommended"`
	// Note 一句话说明（为什么推荐 / 什么条件下能用）
	Note string `json:"note,omitempty"`
}

// storageCapability 当前机器对存储驱动的能力结论（下发给界面）。
//
// Supported 与 Filesystem 是**被观测到的事实**，不是偏好：界面只列 Supported
// 里的驱动，后端也只接受这些值 —— 两边同源，不会出现「界面能选、后端拒绝」。
type storageCapability struct {
	// Filesystem 数据目录所在文件系统类型（探测不到为空）
	Filesystem string `json:"filesystem,omitempty"`
	// MountPoint 数据目录实际所在的挂载点（探测不到为空）
	MountPoint string `json:"mount_point,omitempty"`
	// Supported 当前文件系统支持的驱动（按推荐度排序）
	Supported []storageDriverCandidate `json:"supported"`
	// Detected 是否探测到了文件系统类型（false 时不下支持与否的结论）
	Detected bool `json:"detected"`
	// Note 探测结论的一句话说明
	Note string `json:"note,omitempty"`
}

// supportedDriversOn 由文件系统类型推出可用的驱动集合。
//
// 依据 dockerd 自身对各驱动的检查（docker/docs storage driver 一节）：
//   - overlay2：ext4 / xfs（ftype=1）/ btrfs / f2fs / zfs 上均可用，是默认首选；
//   - fuse-overlayfs：与 overlay2 同适用面，走 FUSE，无需 ftype=1 的 xfs；
//   - btrfs：**只有数据目录就在 btrfs 上**才有意义，要求 mount 带 user_subvol_rm_allowed；
//   - zfs：同理，只有数据目录在 zfs 上才能用（要求挂载点 / 数据集）；
//   - vfs：任何文件系统都能跑，但不做 CoW，性能与占用都很差，仅作兜底与排障；
//   - devicemapper / aufs / overlay（旧版）：已被 Docker 弃用 / 移除，
//     不出现在候选里 —— 26+ 的引擎上写它们与写一个不存在的驱动没有区别。
func supportedDriversOn(fs string) []storageDriverCandidate {
	switch fs {
	case fsBtrfs:
		return []storageDriverCandidate{
			{Name: `overlay2`, Label: `overlay2`, Recommended: true,
				Note: `btrfs 上 overlay2 与 btrfs 驱动均可用，overlay2 兼容性更好`},
			{Name: `btrfs`, Label: `btrfs`, Note: `需要数据目录位于 btrfs 且挂载带 user_subvol_rm_allowed`},
			{Name: `fuse-overlayfs`, Label: `fuse-overlayfs`, Note: `无 rootless / FUSE 需求时不必选`},
			{Name: `vfs`, Label: `vfs（慢，仅排障用）`, Note: `不做 CoW，占用大、性能差`},
		}
	case fsZFS:
		return []storageDriverCandidate{
			{Name: `overlay2`, Label: `overlay2`, Recommended: true,
				Note: `zfs 上 overlay2 与 zfs 驱动均可用，overlay2 兼容性更好`},
			{Name: `zfs`, Label: `zfs`, Note: `要求数据目录位于 zfs 数据集上`},
			{Name: `vfs`, Label: `vfs（慢，仅排障用）`, Note: `不做 CoW，占用大、性能差`},
		}
	case fsExt4, fsExt3, fsExt2, fsXFS, fsF2FS, fsTmpfs, fsVFS:
		// 这一档的共同点：ext 家族 / xfs / f2fs 都是「非 CoW 文件系统」，
		// 只能跑 overlay2 系列；给 btrfs / zfs 选项就是给了一个选了就起不来的项。
		return []storageDriverCandidate{
			{Name: `overlay2`, Label: `overlay2`, Recommended: true,
				Note: `当前文件系统下 Docker 的默认驱动，推荐保持`},
			{Name: `fuse-overlayfs`, Label: `fuse-overlayfs`, Note: `overlay2 不可用（如旧内核）时的替代`},
			{Name: `vfs`, Label: `vfs（慢，仅排障用）`, Note: `不做 CoW，占用大、性能差`},
		}
	default:
		return nil
	}
}

// driverSupportedOn 判断某个驱动在当前文件系统下是否可用。
//
// 只用于**写盘前拦截**：界面上根本不会出现不支持的选项，这里再拦一道是为了
// 兜住手改的请求体与旧版面板留下的表单。文件系统未知时一律放行 ——
// 没有探测结果就没有判断依据，此时拦下会误伤能用的配置。
func driverSupportedOn(driver, fs string) bool {
	if strings.Compare(driver, ``) == 0 || strings.Compare(fs, fsUnknown) == 0 {
		return true
	}
	for _, c := range supportedDriversOn(fs) {
		if strings.Compare(c.Name, driver) == 0 {
			return true
		}
	}
	return false
}

// dataRootFilesystem 探测数据目录所在文件系统类型与挂载点。
//
// 走 /proc/mounts 而不是只看 statfs：statfs 只说得出 magic number，而挂载点
// 是给用户看的证据（「你的数据在 /data 这个 xfs 分区上」）。匹配用**最长前缀**，
// 因为 /data/docker 常挂在 /data 之下，而不是挂在 / 上。
//
// 探测不到时返回空值：调用方据此不下结论（候选留空 + 说明），
// 而不是猜一个 ext4 出来。
func dataRootFilesystem(root string) (fsType, mountPoint string) {
	mounts, err := readProcMounts()
	if err != nil {
		return fsUnknown, ``
	}
	return dataRootFilesystemFrom(root, mounts)
}

// mountEntry /proc/mounts 的一行（只取判断需要的两列）
type mountEntry struct {
	mountPoint string
	fsType     string
}

// readProcMounts 解析 /proc/mounts（挂载点与文件系统类型）。
//
// 转义按内核文档处理：空格 040、制表符 011、换行 012。少了这一步，
// 挂载路径里带空格的机器会匹配不上，进而得出「文件系统未知」。
//
// 挂载表本身不是常量（容器里 /proc/mounts 可能被裁剪，测试要注入固定表），
// 因此单独留一个可替换的读入口。
func readProcMounts() ([]mountEntry, error) {
	raw, err := readMountsRaw()
	if err != nil {
		return nil, err
	}
	return parseMounts(string(raw)), nil
}

// readMountsRaw 读挂载表原文（单测替换此函数注入固定表）。
var readMountsRaw = func() ([]byte, error) {
	return os.ReadFile(procMountsPath)
}

// parseMounts 把挂载表文本解析成条目（纯函数，便于用例直接喂固定内容）。
func parseMounts(raw string) []mountEntry {
	entries := make([]mountEntry, 0, 32)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		entries = append(entries, mountEntry{
			mountPoint: unescapeMountPath(fields[1]),
			fsType:     fields[2],
		})
	}
	return entries
}

// unescapeMountPath 还原 /proc/mounts 里被转义的挂载路径
func unescapeMountPath(path string) string {
	replacer := strings.NewReplacer(`\040`, ` `, `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return replacer.Replace(path)
}

// hasPathPrefix 判断 path 是否落在 mount 之下（按路径段比较，避免 /data 匹配上 /database）。
func hasPathPrefix(path, mount string) bool {
	if strings.Compare(mount, `/`) == 0 {
		return strings.HasPrefix(path, `/`)
	}
	if strings.Compare(path, mount) == 0 {
		return true
	}
	return strings.HasPrefix(path, strings.TrimRight(mount, `/`)+`/`)
}

// probeStorageCapability 组装当前机器的存储驱动能力结论。
//
// 数据目录取「已配置的 data-root」，没配则取引擎实际在用的目录 ——
// 用户改 data-root 时，候选驱动应当跟着新目录所在的文件系统走，
// 而不是跟着 Docker 此刻还在用的老目录。
func (s *Service) probeStorageCapability(cfg *DaemonConfig, runtimeDataRoot string) storageCapability {
	root := dataRootForProbe(cfg, runtimeDataRoot)
	mounts, err := readProcMounts()
	if err != nil {
		return storageCapabilityFrom(root, nil)
	}
	return storageCapabilityFrom(root, mounts)
}

// dataRootForProbe 探测用数据目录：配置优先，其次引擎实际值，最后 Docker 默认。
func dataRootForProbe(cfg *DaemonConfig, runtimeDataRoot string) string {
	if cfg != nil && strings.Compare(strings.TrimSpace(cfg.DataRoot), ``) != 0 {
		return strings.TrimSpace(cfg.DataRoot)
	}
	if strings.Compare(strings.TrimSpace(runtimeDataRoot), ``) != 0 {
		return strings.TrimSpace(runtimeDataRoot)
	}
	return defaultDataRoot
}

// sortedDriverNames 候选驱动名（探测结果用于校验与展示的稳定顺序）。
func sortedDriverNames(candidates []storageDriverCandidate) []string {
	names := make([]string, 0, len(candidates))
	for _, c := range candidates {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

// dataRootFilesystemFrom 用给定挂载表判断数据目录所在文件系统（挂载表注入版）。
//
// 生产走 dataRootFilesystem（读 /proc/mounts）；用例直接喂固定挂载表，
// 避免把「宿主机恰好是什么文件系统」当成断言前提 —— 那种用例换台机器就红。
func dataRootFilesystemFrom(root string, mounts []mountEntry) (fsType, mountPoint string) {
	best, bestLen := ``, -1
	for _, m := range mounts {
		if !hasPathPrefix(root, m.mountPoint) {
			continue
		}
		if len(m.mountPoint) > bestLen {
			best, bestLen = m.mountPoint, len(m.mountPoint)
		}
	}
	if strings.Compare(best, ``) == 0 {
		return fsUnknown, ``
	}
	for _, m := range mounts {
		if strings.Compare(m.mountPoint, best) == 0 && strings.Compare(m.fsType, ``) != 0 {
			return m.fsType, best
		}
	}
	return fsUnknown, best
}

// storageCapabilityFrom 由挂载表组装能力结论（读 /proc/mounts 那条路径共用同一口径）。
func storageCapabilityFrom(root string, mounts []mountEntry) storageCapability {
	fsType, mountPoint := dataRootFilesystemFrom(root, mounts)
	capability := storageCapability{Filesystem: fsType, MountPoint: mountPoint}
	if strings.Compare(fsType, fsUnknown) == 0 {
		capability.Note = `未能识别数据目录所在文件系统，未收窄存储驱动候选`
		return capability
	}
	capability.Detected = true
	capability.Supported = supportedDriversOn(fsType)
	capability.Note = `数据目录位于 ` + mountPoint + `（` + fsType + `），仅列出该文件系统支持的驱动`
	return capability
}
