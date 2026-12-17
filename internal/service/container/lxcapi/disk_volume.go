// disk_volume.go LXC 附加磁盘的创建、挂载、卸载与删除。
//
// 每个磁盘是 disk/<容器 ID>/<磁盘名> 下的目录卷；挂载写入容器的
// lxc.mount.entry，运行中的容器会先停止、改配置、再恢复运行，保证
// 配置与实际挂载一致（与 PVE 修改 mp 后需要重启容器的行为一致）。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

var lxcDiskMu sync.Mutex

// ListContainerDisks 列出容器附加磁盘。
func ListContainerDisks(name string) ([]containermodel.LXCDiskInfo, error) {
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
	if _, err = containerID(name); err != nil {
		return nil, err
	}
	root := containerDiskRootByName(name)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return []containermodel.LXCDiskInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf(`读取磁盘目录失败: %w`, err)
	}
	cfg := readContainerConfig(name)
	out := make([]containermodel.LXCDiskInfo, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), `.`) || strings.Compare(entry.Name(), rootfsDiskName) == 0 {
			continue
		}
		if !validDiskName(entry.Name()) {
			continue
		}
		path := filepath.Join(root, entry.Name())
		target, attached := diskMountTargetInConfig(cfg, path)
		info := containermodel.LXCDiskInfo{
			Name: entry.Name(), Path: path, Target: target, Attached: attached,
			UsedBytes: directoryUsedBytes(path),
		}
		if fi, statErr := entry.Info(); statErr == nil {
			info.CreatedUnix = fi.ModTime().Unix()
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CreateContainerDisk 创建附加磁盘；Target 非空时同时挂载。
func CreateContainerDisk(opt containermodel.LXCDiskCreateOptions) (containermodel.LXCDiskActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, id, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	diskName := strings.TrimSpace(opt.DiskName)
	if !validDiskName(diskName) {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘名非法（字母数字开头，仅含字母数字 _ . -，不能叫 rootfs）`)
	}
	target := ``
	if strings.Compare(strings.TrimSpace(opt.Target), ``) != 0 {
		target, err = normalizeDiskTarget(opt.Target)
		if err != nil {
			return containermodel.LXCDiskActionResult{}, err
		}
	}
	path := containerDataDiskPathFor(name, diskName)
	if _, statErr := os.Stat(path); statErr == nil {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘 %s 已存在`, diskName)
	}
	if err := os.MkdirAll(path, 0o750); err != nil { // #nosec G301 -- 容器私有卷目录。
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`创建磁盘目录失败: %w`, err)
	}
	result := containermodel.LXCDiskActionResult{Name: name}
	if target != "" {
		result, err = attachDiskLocked(name, id, diskName, target)
		if err != nil {
			return containermodel.LXCDiskActionResult{}, err
		}
		return result, nil
	}
	info, err := inspectDisk(name, id, diskName)
	result.Disk = info
	return result, err
}

// AttachContainerDisk 把附加磁盘挂载到容器内路径。
func AttachContainerDisk(opt containermodel.LXCDiskAttachOptions) (containermodel.LXCDiskActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, id, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	diskName := strings.TrimSpace(opt.DiskName)
	if !validDiskName(diskName) {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘名非法`)
	}
	target, err := normalizeDiskTarget(opt.Target)
	if err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	return attachDiskLocked(name, id, diskName, target)
}

func attachDiskLocked(name string, id int64, diskName, target string) (containermodel.LXCDiskActionResult, error) {
	path := containerDataDiskPathFor(name, diskName)
	if _, err := os.Stat(path); err != nil {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘 %s 不存在`, diskName)
	}
	cfg := readContainerConfig(name)
	if current, attached := diskMountTargetInConfig(cfg, path); attached {
		if strings.Compare(current, target) == 0 {
			info, _ := inspectDisk(name, id, diskName)
			return containermodel.LXCDiskActionResult{Name: name, Disk: info}, nil
		}
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘 %s 已挂载到 %s，请先卸载`, diskName, current)
	}
	if targetInUse(cfg, path, target) {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`目标路径 %s 已被其他挂载占用`, target)
	}

	wasRunning := wasRunningState(name)
	var err error
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return containermodel.LXCDiskActionResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err = addMountEntry(name, path, target); err != nil {
		restartContainerIf(name, wasRunning)
		return containermodel.LXCDiskActionResult{}, err
	}
	if wasRunning {
		if _, err = runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			_ = removeMountEntry(name, path)
			restartContainerIf(name, true)
			return containermodel.LXCDiskActionResult{}, fmt.Errorf(`挂载后启动容器失败: %w`, err)
		}
	}
	info, inspectErr := inspectDisk(name, id, diskName)
	if inspectErr != nil {
		info = containermodel.LXCDiskInfo{Name: diskName, Path: path, Target: target, Attached: true}
	}
	return containermodel.LXCDiskActionResult{Name: name, Disk: info, Restarted: wasRunning}, nil
}

// DetachContainerDisk 卸载附加磁盘。
func DetachContainerDisk(opt containermodel.LXCDiskDetachOptions) (containermodel.LXCDiskActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, id, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	diskName := strings.TrimSpace(opt.DiskName)
	if !validDiskName(diskName) {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘名非法`)
	}
	path := containerDataDiskPathFor(name, diskName)
	target, attached := diskMountTargetInConfig(readContainerConfig(name), path)
	if !attached {
		info, _ := inspectDisk(name, id, diskName)
		return containermodel.LXCDiskActionResult{Name: name, Disk: info}, nil
	}

	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return containermodel.LXCDiskActionResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err = removeMountEntry(name, path); err != nil {
		restartContainerIf(name, wasRunning)
		return containermodel.LXCDiskActionResult{}, err
	}
	if wasRunning {
		if _, err = runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			_ = addMountEntry(name, path, target)
			restartContainerIf(name, true)
			return containermodel.LXCDiskActionResult{}, fmt.Errorf(`卸载后启动容器失败: %w`, err)
		}
	}
	info, inspectErr := inspectDisk(name, id, diskName)
	if inspectErr != nil {
		info = containermodel.LXCDiskInfo{Name: diskName, Path: path}
	}
	return containermodel.LXCDiskActionResult{Name: name, Disk: info, Restarted: wasRunning}, nil
}

// RemoveContainerDisk 删除未挂载的附加磁盘。
func RemoveContainerDisk(opt containermodel.LXCDiskRemoveOptions) (containermodel.LXCDiskActionResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	name, _, err := diskContainer(opt.Name)
	if err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	diskName := strings.TrimSpace(opt.DiskName)
	if !validDiskName(diskName) {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘名非法`)
	}
	path := containerDataDiskPathFor(name, diskName)
	if _, err := os.Stat(path); err != nil {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘 %s 不存在`, diskName)
	}
	if target, attached := diskMountTargetInConfig(readContainerConfig(name), path); attached {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`磁盘 %s 仍挂载在 %s，请先卸载`, diskName, target)
	}
	if err := os.RemoveAll(path); err != nil {
		return containermodel.LXCDiskActionResult{}, fmt.Errorf(`删除磁盘目录失败: %w`, err)
	}
	return containermodel.LXCDiskActionResult{Name: name, Disk: containermodel.LXCDiskInfo{Name: diskName, Path: path}}, nil
}

func diskContainer(name string) (string, int64, error) {
	name = strings.TrimSpace(name)
	if !validContainerName(name) {
		return ``, 0, errors.New(`容器名不合法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return ``, 0, err
	}
	if !exists {
		return ``, 0, fmt.Errorf(`容器 %s 不存在`, name)
	}
	id, err := containerID(name)
	if err != nil {
		return ``, 0, err
	}
	return name, id, nil
}

func inspectDisk(name string, id int64, diskName string) (containermodel.LXCDiskInfo, error) {
	_ = id
	path := containerDataDiskPathFor(name, diskName)
	info := containermodel.LXCDiskInfo{Name: diskName, Path: path}
	if _, err := os.Stat(path); err != nil {
		return info, fmt.Errorf(`磁盘 %s 不存在`, diskName)
	}
	target, attached := diskMountTargetInConfig(readContainerConfig(name), path)
	info.Target, info.Attached = target, attached
	info.UsedBytes = directoryUsedBytes(path)
	if fi, err := os.Stat(path); err == nil {
		info.CreatedUnix = fi.ModTime().Unix()
	}
	return info, nil
}

func wasRunningState(name string) bool {
	status, running, paused, _ := containerState(name)
	return running || paused || strings.EqualFold(status, `running`)
}

func restartContainerIf(name string, running bool) {
	if running {
		_, _ = runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`)
	}
}
