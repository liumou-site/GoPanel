// bind_mount.go 宿主机目录绑定挂载的列表、新增与移除。
//
// 绑定挂载与面板管理的附加磁盘共用 lxc.mount.entry，但职责不同：
//   - 附加磁盘：源目录在 disk/<容器 ID>/ 下，由磁盘管理接口创建/删除；
//   - 绑定挂载：源目录是宿主机已有目录，面板只写配置，不碰源数据。
//
// 运行中的容器修改挂载配置后需要重启才能生效，行为与 PVE 修改 mp 一致。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// ListContainerBinds 列出容器上由宿主机目录绑定而来的挂载。
// 面板管理的附加磁盘不在此列（它们走磁盘管理接口）。
func ListContainerBinds(name string) ([]containermodel.LXCBindMount, error) {
	name = strings.TrimSpace(name)
	if !validContainerName(name) {
		return nil, errors.New(`容器名不合法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf(`容器 %s 不存在`, name)
	}
	id, err := containerID(name)
	if err != nil {
		return nil, err
	}
	cfg := readContainerConfig(name)
	out := make([]containermodel.LXCBindMount, 0, len(cfg.mounts))
	for _, entry := range cfg.mounts {
		source, target, readonly, ok := parseMountEntryMode(entry)
		if !ok || bindSourceManaged(id, source) {
			continue
		}
		out = append(out, containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: readonly})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Target != out[j].Target {
			return out[i].Target < out[j].Target
		}
		return out[i].Source < out[j].Source
	})
	return out, nil
}

// AddContainerBind 新增一条宿主机目录绑定挂载。
func AddContainerBind(opt containermodel.LXCBindMountAddOptions) (containermodel.LXCBindMountActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, id, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	source, err := normalizeBindSource(opt.Source, true)
	if err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	if bindSourceManaged(id, source) {
		return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, source)
	}
	target, err := normalizeDiskTarget(opt.Target)
	if err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	cfg := readContainerConfig(name)
	if current, mounted := diskMountTargetInConfig(cfg, source); mounted {
		if current != target {
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`目录 %s 已挂载到 %s，请先移除`, source, current)
		}
		currentRO := mountEntryReadOnly(cfg, source)
		if currentRO == opt.ReadOnly {
			return containermodel.LXCBindMountActionResult{
				Name: name, Bind: containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: opt.ReadOnly},
			}, nil
		}
		return updateContainerBindMode(name, source, target, opt.ReadOnly)
	}
	if targetInUse(cfg, source, target) {
		return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`目标路径 %s 已被其他挂载占用`, target)
	}

	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err = appendMountLine(name, `lxc.mount.entry = `+bindMountEntry(source, target, opt.ReadOnly)); err != nil {
		restartContainerIf(name, wasRunning)
		return containermodel.LXCBindMountActionResult{}, err
	}
	if wasRunning {
		if _, err = runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			_ = removeMountLinesBySource(name, source)
			restartContainerIf(name, true)
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`挂载后启动容器失败: %w`, err)
		}
	}
	return containermodel.LXCBindMountActionResult{
		Name: name, Bind: containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: opt.ReadOnly},
		Restarted: wasRunning,
	}, nil
}

// RemoveContainerBind 移除一条宿主机目录绑定挂载（不删除源目录）。
func RemoveContainerBind(opt containermodel.LXCBindMountRemoveOptions) (containermodel.LXCBindMountActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, id, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	source, err := normalizeBindSource(opt.Source, false)
	if err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	if bindSourceManaged(id, source) {
		return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, source)
	}
	cfg := readContainerConfig(name)
	target, mounted := diskMountTargetInConfig(cfg, source)
	if !mounted {
		return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`目录 %s 没有绑定到容器 %s`, source, name)
	}
	readonly := mountEntryReadOnly(cfg, source)

	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err = removeMountLinesBySource(name, source); err != nil {
		restartContainerIf(name, wasRunning)
		return containermodel.LXCBindMountActionResult{}, err
	}
	if wasRunning {
		if _, err = runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			_ = appendMountLine(name, `lxc.mount.entry = `+bindMountEntry(source, target, readonly))
			restartContainerIf(name, true)
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`移除挂载后启动容器失败: %w`, err)
		}
	}
	return containermodel.LXCBindMountActionResult{
		Name: name, Bind: containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: readonly},
		Restarted: wasRunning,
	}, nil
}

// updateContainerBindMode 改写已有绑定的读写模式；运行中容器短暂停止后自动恢复。
func updateContainerBindMode(name, source, target string, readonly bool) (containermodel.LXCBindMountActionResult, error) {
	currentRO := mountEntryReadOnly(readContainerConfig(name), source)
	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err := runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err := removeMountLinesBySource(name, source); err != nil {
		restartContainerIf(name, wasRunning)
		return containermodel.LXCBindMountActionResult{}, err
	}
	if err := appendMountLine(name, `lxc.mount.entry = `+bindMountEntry(source, target, readonly)); err != nil {
		_ = appendMountLine(name, `lxc.mount.entry = `+bindMountEntry(source, target, currentRO))
		restartContainerIf(name, wasRunning)
		return containermodel.LXCBindMountActionResult{}, err
	}
	if wasRunning {
		if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			_ = removeMountLinesBySource(name, source)
			_ = appendMountLine(name, `lxc.mount.entry = `+bindMountEntry(source, target, currentRO))
			restartContainerIf(name, true)
			return containermodel.LXCBindMountActionResult{}, fmt.Errorf(`切换读写模式后启动容器失败: %w`, err)
		}
	}
	return containermodel.LXCBindMountActionResult{
		Name: name, Bind: containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: readonly},
		Restarted: wasRunning,
	}, nil
}

// bindMountEntry 生成绑定挂载的 lxc.mount.entry 值。
func bindMountEntry(source, target string, readonly bool) string {
	opts := `bind,create=dir,rw`
	if readonly {
		opts = `bind,create=dir,ro`
	}
	return fmt.Sprintf(`%s %s none %s 0 0`, source, diskMountTarget(target), opts)
}

// appendMountLine 向配置追加一条挂载行（已存在则跳过）。
func appendMountLine(name, line string) error {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	if strings.Contains(string(data), line) {
		return nil
	}
	text := strings.TrimRight(string(data), "\n") + "\n" + line + "\n"
	// #nosec G306 G703 -- LXC 配置默认权限，路径由已校验容器名拼接。
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	return nil
}

// removeMountLinesBySource 删除指定源目录的全部挂载行。
func removeMountLinesBySource(name, source string) error {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	lines := strings.Split(string(data), "\n")
	kept := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		values := strings.SplitN(trim, `=`, 2)
		if !strings.HasPrefix(trim, `lxc.mount.entry`) || len(values) != 2 {
			kept = append(kept, line)
			continue
		}
		src, _, _, ok := parseMountEntryMode(strings.TrimSpace(values[1]))
		if ok && src == filepath.Clean(source) {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		return nil
	}
	// #nosec G306 G703 -- LXC 配置默认权限，路径由已校验容器名拼接。
	if err := os.WriteFile(path, []byte(strings.Join(kept, "\n")), 0o640); err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	return nil
}
