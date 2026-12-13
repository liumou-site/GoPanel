// archive_rootfs.go LXC rootfs 归档与复制底层操作。
//
// 支持两种 rootfs 后端：
//   - dir：直接 tar 目录；
//   - loop：停止容器后把 raw 镜像只读挂载到临时目录再 tar。
//
// 其他后端（lvm/zfs/btrfs）在宿主机上需要额外挂载步骤，当前明确返回不支持，
// 避免做出一个看似成功但内容不完整的镜像。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const archiveTimeout = 6 * time.Hour

// rootfsArchiveSource 返回可用于 tar 的 rootfs 目录与清理函数。
func rootfsArchiveSource(name string) (string, string, func(), error) {
	cfg := readContainerConfig(name)
	kind, path := rootfsSpec(cfg)
	switch kind {
	case `dir`:
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return ``, kind, func() {}, fmt.Errorf(`目录型 rootfs 不存在或不可读: %s`, path)
		}
		return path, kind, func() {}, nil
	case `loop`:
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return ``, kind, func() {}, fmt.Errorf(`loop rootfs 镜像不存在: %s`, path)
		}
		mountDir, err := os.MkdirTemp(``, `gopanel-lxc-rootfs-*`)
		if err != nil {
			return ``, kind, func() {}, fmt.Errorf(`创建临时挂载点失败: %w`, err)
		}
		cleanup := func() { _ = os.RemoveAll(mountDir) }
		if _, err := runHostFixed(2*time.Minute, `mount`, []string{`-o`, `ro,loop`, path, mountDir}, 0); err != nil {
			cleanup()
			return ``, kind, func() {}, fmt.Errorf(`只读挂载 loop rootfs 失败: %w`, err)
		}
		cleanup = func() {
			_, _ = runHostFixed(2*time.Minute, `umount`, []string{mountDir}, 0)
			_ = os.RemoveAll(mountDir)
		}
		return mountDir, kind, cleanup, nil
	default:
		return ``, kind, func() {}, fmt.Errorf(`rootfs 后端 %s 暂不支持制作模板或导出`, kind)
	}
}

// archiveRootfs 把容器 rootfs 打包为 tar.gz；调用方需保证容器已停止。
func archiveRootfs(name, dest string) (string, error) {
	source, kind, cleanup, err := rootfsArchiveSource(name)
	if err != nil {
		return kind, err
	}
	defer cleanup()
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return kind, fmt.Errorf(`创建归档目录失败: %w`, err)
	}
	// --numeric-owner 保留 uid/gid；--xattrs 保留 capability 等扩展属性，
	// 否则恢复出来的模板可能缺少 ping 等依赖的特权。
	if _, err := runHostFixed(archiveTimeout, `tar`,
		[]string{`--numeric-owner`, `--xattrs`, `-czf`, dest, `-C`, source, `.`}, 0); err != nil {
		return kind, fmt.Errorf(`打包 rootfs 失败: %w`, err)
	}
	return kind, nil
}

// copyTree 复制目录树（保留权限、属主与硬链接，优先 reflink）。
func copyTree(source, dest string) error {
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return fmt.Errorf(`创建目标目录失败: %w`, err)
	}
	args := []string{`-a`, `--reflink=auto`, source + `/.`, dest}
	if _, err := runHostFixed(archiveTimeout, `cp`, args, 0); err != nil {
		return fmt.Errorf(`复制 rootfs 目录失败: %w`, err)
	}
	return nil
}

// copySparseFile 复制 loop 镜像，保持稀疏文件不膨胀。
func copySparseFile(source, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return fmt.Errorf(`创建 loop 镜像目录失败: %w`, err)
	}
	if _, err := runHostFixed(archiveTimeout, `cp`, []string{`--sparse=always`, `--reflink=auto`, source, dest}, 0); err != nil {
		return fmt.Errorf(`复制 loop 镜像失败: %w`, err)
	}
	return nil
}

// rewriteCloneConfig 生成克隆容器的 config：改 rootfs/名称、去 MAC 与自启，
// 并把面板附加磁盘的源路径迁移到新容器 ID 目录。
func rewriteCloneConfig(sourceName, newName string, newID int64, newRootfs string) ([]byte, []string, error) {
	path := filepath.Join(lxcPath(), sourceName, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf(`读取源容器配置失败: %w`, err)
	}
	oldRoot := containerDiskRoot(mustContainerID(sourceName))
	newRoot := containerDiskRoot(newID)
	var warnings []string
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		key, value, ok := strings.Cut(trim, `=`)
		if !ok {
			out = append(out, line)
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case key == `lxc.rootfs.path`:
			out = append(out, `lxc.rootfs.path = `+newRootfs)
		case key == `lxc.uts.name`:
			out = append(out, `lxc.uts.name = `+newName)
		case strings.HasPrefix(key, `lxc.net.`) && strings.HasSuffix(key, `.hwaddr`):
			// 克隆必须换 MAC，否则与原容器在同一桥冲突。
			continue
		case strings.HasPrefix(key, `lxc.start.`):
			// 克隆默认不继承自启策略，由用户在新容器上重新配置。
			continue
		case key == `lxc.mount.entry`:
			src, target, mounted := parseDiskMountEntry(value)
			if mounted && strings.HasPrefix(src, oldRoot+string(filepath.Separator)) {
				rel := strings.TrimPrefix(src, oldRoot+string(filepath.Separator))
				src = filepath.Join(newRoot, rel)
			}
			opts := mountEntryOptions(value)
			out = append(out, fmt.Sprintf(`lxc.mount.entry = %s %s none %s 0 0`,
				src, diskMountTarget(target), opts))
		case strings.HasPrefix(key, `lxc.net.`) && strings.HasSuffix(key, `.ipv4.address`):
			if value != `` {
				warnings = append(warnings, `克隆容器沿用了源容器的静态 IP `+value+`，同时启动两个容器可能冲突`)
			}
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	return []byte(strings.Join(out, "\n")), warnings, nil
}

func mountEntryOptions(entry string) string {
	fields := strings.Fields(entry)
	if len(fields) < 4 {
		return `bind,create=dir`
	}
	return fields[3]
}

func mustContainerID(name string) int64 {
	id, _ := containerID(name)
	return id
}

// cloneContainerRootfs 把源 rootfs 复制到新容器 ID 的磁盘目录。
func cloneContainerRootfs(newName string, newID int64, kind, source string) (string, error) {
	switch kind {
	case `dir`:
		dest := containerRootfsPath(newID)
		if err := copyTree(source, dest); err != nil {
			return ``, err
		}
		return `dir:` + dest, nil
	case `loop`:
		dest := filepath.Join(containerDiskRoot(newID), `rootdev`)
		if err := copySparseFile(source, dest); err != nil {
			return ``, err
		}
		// loop rootfs 需要一个挂载点目录（与扩容迁移后的目录布局一致）。
		if err := os.MkdirAll(filepath.Join(lxcPath(), newName, `rootfs`), 0o755); err != nil { // #nosec G301 -- LXC 挂载点。
			return ``, err
		}
		return `loop:` + dest, nil
	default:
		return ``, fmt.Errorf(`rootfs 后端 %s 暂不支持克隆`, kind)
	}
}

// cloneDataDisks 复制源容器的面板附加磁盘，并返回是否有磁盘被复制。
func cloneDataDisks(sourceID, newID int64) error {
	root := containerDiskRoot(sourceID)
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf(`读取源容器磁盘目录失败: %w`, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.Compare(name, rootfsDiskName) == 0 || strings.Compare(name, `rootdev`) == 0 || strings.HasPrefix(name, `.`) {
			continue
		}
		if !entry.IsDir() || !validDiskName(name) {
			continue
		}
		if err := copyTree(containerDataDiskPath(sourceID, name), containerDataDiskPath(newID, name)); err != nil {
			return fmt.Errorf(`复制数据磁盘 %s 失败: %w`, name, err)
		}
	}
	return nil
}
