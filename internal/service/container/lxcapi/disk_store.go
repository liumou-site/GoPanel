// disk_store.go LXC 附加磁盘的宿主机目录布局与 lxc.mount.entry 解析。
//
// 目录布局固定为 /opt/gopanel/data/lxc/disk/<容器数字 ID>/<磁盘名>，
// 新容器 rootfs 也使用同一个 ID 目录下的 rootfs 子目录。磁盘以目录卷
// 形式存在，挂载通过 lxc.mount.entry 绑定到容器内目标路径。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// defaultLXCDiskRoot 面板统一磁盘目录；测试可用环境变量覆盖。
const defaultLXCDiskRoot = `/opt/gopanel/data/lxc/disk`

const (
	diskNameMaxLen = 64
	rootfsDiskName = `rootfs`
)

var diskNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// lxcDiskRoot 返回磁盘根目录。
func lxcDiskRoot() string {
	if v := strings.TrimSpace(os.Getenv(`GOPANEL_LXC_DISK_DIR`)); strings.Compare(v, ``) != 0 && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return defaultLXCDiskRoot
}

// containerDiskRoot 返回某个容器 ID 的磁盘目录。
func containerDiskRoot(id int64) string {
	return filepath.Join(lxcDiskRoot(), strconv.FormatInt(id, 10))
}

// containerRootfsPath 返回新建容器 rootfs 目录。
func containerRootfsPath(id int64) string {
	return filepath.Join(containerDiskRoot(id), rootfsDiskName)
}

// containerDataDiskPath 返回某个数据磁盘目录。
func containerDataDiskPath(id int64, diskName string) string {
	return filepath.Join(containerDiskRoot(id), diskName)
}

// configuredRootfsDir 读取容器配置，返回可写的目录型 rootfs 路径。
func configuredRootfsDir(name string) string {
	kind, path := rootfsSpec(readContainerConfig(name))
	if strings.Compare(kind, `dir`) == 0 && strings.Compare(path, ``) != 0 {
		return path
	}
	return filepath.Join(lxcPath(), name, rootfsDiskName)
}

func validDiskName(name string) bool {
	name = strings.TrimSpace(name)
	if strings.Compare(name, ``) == 0 || len(name) > diskNameMaxLen {
		return false
	}
	if strings.Compare(name, rootfsDiskName) == 0 {
		return false
	}
	return diskNamePattern.MatchString(name)
}

// normalizeDiskTarget 校验并归一化容器内挂载路径。
func normalizeDiskTarget(target string) (string, error) {
	target = strings.TrimSpace(target)
	if strings.Compare(target, ``) == 0 {
		return ``, errors.New(`容器内挂载路径不能为空`)
	}
	if !strings.HasPrefix(target, `/`) {
		return ``, fmt.Errorf(`容器内挂载路径必须是以 / 开头的绝对路径: %s`, target)
	}
	clean := filepath.Clean(target)
	if strings.Compare(clean, `/`) == 0 {
		return ``, errors.New(`不能挂载到容器根目录 /`)
	}
	for _, segment := range strings.Split(target, `/`) {
		if strings.Compare(segment, `..`) == 0 {
			return ``, errors.New(`挂载路径不能包含 ..`)
		}
	}
	for _, reserved := range []string{`/proc`, `/sys`, `/dev`, `/etc`, `/usr`, `/bin`, `/sbin`, `/lib`, `/boot`, `/run`} {
		if strings.Compare(clean, reserved) == 0 || strings.HasPrefix(clean, reserved+`/`) {
			return ``, fmt.Errorf(`不能挂载到系统保留路径 %s`, clean)
		}
	}
	return clean, nil
}

func diskMountTarget(target string) string {
	return strings.TrimPrefix(target, `/`)
}

func diskMountEntry(source, target string) string {
	return fmt.Sprintf(`%s %s none bind,create=dir 0 0`, source, diskMountTarget(target))
}

// parseDiskMountEntry 解析 lxc.mount.entry，返回宿主机源目录与容器内目标路径。
func parseDiskMountEntry(entry string) (string, string, bool) {
	fields := strings.Fields(entry)
	if len(fields) < 2 {
		return ``, ``, false
	}
	source := filepath.Clean(strings.TrimSpace(fields[0]))
	target := strings.TrimSpace(fields[1])
	if !strings.HasPrefix(target, `/`) {
		target = `/` + target
	}
	target = filepath.Clean(target)
	if strings.Compare(source, ``) == 0 || strings.Compare(target, `/`) == 0 {
		return ``, ``, false
	}
	return source, target, true
}

// diskMountTargetInConfig 在配置挂载中查找指定源目录对应的目标路径。
func diskMountTargetInConfig(cfg containerConfig, source string) (string, bool) {
	source = filepath.Clean(source)
	for _, entry := range cfg.mounts {
		src, target, ok := parseDiskMountEntry(entry)
		if !ok || strings.Compare(src, source) != 0 {
			continue
		}
		return target, true
	}
	return ``, false
}

// targetInUse 判断目标路径是否已被其他挂载占用。
func targetInUse(cfg containerConfig, source, target string) bool {
	for _, entry := range cfg.mounts {
		src, tgt, ok := parseDiskMountEntry(entry)
		if !ok || strings.Compare(src, filepath.Clean(source)) == 0 {
			continue
		}
		if strings.Compare(tgt, target) == 0 || strings.HasPrefix(tgt, target+`/`) || strings.HasPrefix(target, tgt+`/`) {
			return true
		}
	}
	return false
}

// addMountEntry 向容器配置追加挂载行。
func addMountEntry(name, source, target string) error {
	cfgPath := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	line := `lxc.mount.entry = ` + diskMountEntry(source, target)
	text := strings.TrimRight(string(data), "\n")
	if strings.Contains(text, line) {
		return nil
	}
	text += "\n" + line + "\n"
	// #nosec G306 G703 -- LXC 配置默认权限，路径由已校验容器名拼接。
	if err := os.WriteFile(cfgPath, []byte(text), 0o640); err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	return nil
}

// removeMountEntry 删除指定源目录的挂载行。
func removeMountEntry(name, source string) error {
	cfgPath := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	lines := strings.Split(string(data), "\n")
	kept := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, `lxc.mount.entry`) {
			kept = append(kept, line)
			continue
		}
		values := strings.SplitN(trim, `=`, 2)
		if len(values) != 2 {
			kept = append(kept, line)
			continue
		}
		src, _, ok := parseDiskMountEntry(strings.TrimSpace(values[1]))
		if ok && strings.Compare(src, filepath.Clean(source)) == 0 {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		return nil
	}
	// #nosec G306 G703 -- LXC 配置默认权限，路径由已校验容器名拼接。
	if err := os.WriteFile(cfgPath, []byte(strings.Join(kept, "\n")), 0o640); err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	return nil
}

// removeContainerDiskRoot 删除容器 ID 目录（容器销毁时调用）。
func removeContainerDiskRoot(id int64) error {
	if id <= 0 {
		return nil
	}
	path := containerDiskRoot(id)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// #nosec G304 -- 路径由固定磁盘根目录与数字 ID 拼接。
	return os.RemoveAll(path)
}
