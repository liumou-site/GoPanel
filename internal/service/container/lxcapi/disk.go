// disk.go LXC 容器磁盘容量查询与扩容入口。
package lxcapi

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	// 容量参数边界：1 GiB ~ 1 TiB，避免误把 MB 当 GB 或写出异常超大镜像。
	diskMinBytes = int64(1) << 30
	diskMaxBytes = int64(1) << 40
	// 目录型 rootfs 迁移时至少给现有数据留 512 MiB 余量。
	diskCopyMarginBytes = int64(512) << 20
	// lxc-copy / 文件系统扩展的最长等待时间。
	diskCopyTimeout = 10 * time.Minute
	diskGrowTimeout = 5 * time.Minute
)

// DiskInfo LXC 容器磁盘容量视图。
type DiskInfo struct {
	Name           string `json:"name"`            // 容器名
	RootfsType     string `json:"rootfs_type"`     // dir / loop / block / lvm / zfs / btrfs 等
	RootfsPath     string `json:"rootfs_path"`     // 当前 rootfs 路径
	CapacityBytes  int64  `json:"capacity_bytes"`  // 容量（目录型为 0，表示共用宿主机）
	UsedBytes      int64  `json:"used_bytes"`      // 已用空间
	AvailableBytes int64  `json:"available_bytes"` // 文件系统可用空间
	HostFreeBytes  int64  `json:"host_free_bytes"` // 宿主机 LXC 目录所在文件系统可用空间
	CanResize      bool   `json:"can_resize"`      // 是否支持扩容
	ResizeMode     string `json:"resize_mode"`     // convert_loop / grow_loop / unsupported
	Reason         string `json:"reason,omitempty"`
}

// DiskResizeOptions 扩容参数。
type DiskResizeOptions struct {
	Name        string `json:"name" binding:"required"`         // 容器名
	TargetBytes int64  `json:"target_bytes" binding:"required"` // 目标容量（字节）
}

// DiskResizeResult 扩容结果。
type DiskResizeResult struct {
	Name          string `json:"name"`
	RootfsType    string `json:"rootfs_type"`
	RootfsPath    string `json:"rootfs_path"`
	TargetBytes   int64  `json:"target_bytes"`
	CapacityBytes int64  `json:"capacity_bytes"`
	BackupPath    string `json:"backup_path,omitempty"`
	Restarted     bool   `json:"restarted"`
}

// InspectContainerDisk 查询 LXC 容器磁盘容量。
func InspectContainerDisk(name string) (DiskInfo, error) {
	if !validContainerName(name) {
		return DiskInfo{}, errors.New(`容器名不合法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return DiskInfo{}, err
	}
	if !exists {
		return DiskInfo{}, fmt.Errorf(`容器 %s 不存在`, name)
	}
	cfg := readContainerConfig(name)
	rootfsType, rootfsPath := rootfsSpec(cfg)
	hostFree := freeBytes(lxcPath())
	if strings.Compare(rootfsPath, ``) != 0 {
		hostFree = hostPathFreeBytes(filepath.Dir(rootfsPath))
	}
	info := DiskInfo{
		Name:          name,
		RootfsType:    rootfsType,
		RootfsPath:    rootfsPath,
		ResizeMode:    `unsupported`,
		HostFreeBytes: hostFree,
	}
	if strings.Compare(rootfsType, ``) == 0 {
		info.Reason = `容器配置缺少 lxc.rootfs.path`
		return info, nil
	}
	switch rootfsType {
	case `dir`:
		info.ResizeMode = `convert_loop`
		info.CanResize = true
		info.UsedBytes = directoryUsedBytes(rootfsPath)
		info.Reason = `目录型 rootfs 与宿主机共用文件系统；扩容将复制为独立 loop 镜像，原目录保留为备份`
	case `loop`:
		info.ResizeMode = `grow_loop`
		info.CanResize = true
		info.CapacityBytes, info.UsedBytes, info.AvailableBytes = loopDiskUsage(rootfsPath)
		if info.CapacityBytes <= 0 {
			info.CanResize = false
			info.Reason = `无法读取 loop 镜像容量`
		}
	default:
		info.Reason = `当前 rootfs 后端为 ` + rootfsType + `，暂不支持自动扩容`
	}
	return info, nil
}

// ResizeContainerDisk 扩容 LXC 容器磁盘。目录型 rootfs 会迁移为 loop 镜像，
// 已经是 loop 的容器原地扩容。容器运行中会先停止，完成后恢复运行。
func ResizeContainerDisk(opt DiskResizeOptions) (DiskResizeResult, error) {
	info, err := InspectContainerDisk(strings.TrimSpace(opt.Name))
	if err != nil {
		return DiskResizeResult{}, err
	}
	if !info.CanResize {
		return DiskResizeResult{}, errors.New(info.Reason)
	}
	if err = validateDiskTarget(info, opt.TargetBytes); err != nil {
		return DiskResizeResult{}, err
	}
	status, running, paused, _ := containerState(info.Name)
	wasRunning := running || paused || strings.EqualFold(status, `running`)
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, info.Name); err != nil {
			return DiskResizeResult{}, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}

	var backupPath string
	switch info.RootfsType {
	case `dir`:
		backupPath, err = migrateDirToLoop(info, opt.TargetBytes)
	case `loop`:
		err = growLoopImage(info, opt.TargetBytes)
	default:
		err = errors.New(info.Reason)
	}
	if err != nil {
		if wasRunning {
			_, _ = runLXCTimeout(`start`, 60*time.Second, `-n`, info.Name, `-d`)
		}
		return DiskResizeResult{}, err
	}

	restarted := false
	if wasRunning {
		if _, err = runLXCTimeout(`start`, 60*time.Second, `-n`, info.Name, `-d`); err != nil {
			// 目录型 rootfs 已发生 swap，启动失败时回滚到旧目录，避免容器不可用。
			if info.RootfsType == `dir` && strings.Compare(backupPath, ``) != 0 {
				_ = rollbackDirMigration(info.Name, backupPath)
			}
			return DiskResizeResult{}, fmt.Errorf(`扩容后启动容器失败: %w`, err)
		}
		restarted = true
	}

	newInfo, inspectErr := InspectContainerDisk(info.Name)
	if inspectErr != nil {
		newInfo = info
	}
	return DiskResizeResult{
		Name:          info.Name,
		RootfsType:    newInfo.RootfsType,
		RootfsPath:    newInfo.RootfsPath,
		TargetBytes:   opt.TargetBytes,
		CapacityBytes: newInfo.CapacityBytes,
		BackupPath:    backupPath,
		Restarted:     restarted,
	}, nil
}

func validateDiskTarget(info DiskInfo, target int64) error {
	if target < diskMinBytes {
		return fmt.Errorf(`目标容量不能小于 %s`, formatDiskBytes(diskMinBytes))
	}
	if target > diskMaxBytes {
		return fmt.Errorf(`目标容量不能超过 %s`, formatDiskBytes(diskMaxBytes))
	}
	if info.CapacityBytes > 0 && target <= info.CapacityBytes {
		return fmt.Errorf(`目标容量必须大于当前容量 %s`, formatDiskBytes(info.CapacityBytes))
	}
	if info.RootfsType == `dir` && info.UsedBytes > 0 && target < info.UsedBytes+diskCopyMarginBytes {
		return fmt.Errorf(`目标容量过小：已使用 %s，至少需要 %s`,
			formatDiskBytes(info.UsedBytes), formatDiskBytes(info.UsedBytes+diskCopyMarginBytes))
	}
	return nil
}

// migrateDirToLoop 把目录型 rootfs 复制为 loop 镜像并扩展到 target。
// 返回旧 rootfs 备份目录；失败时源容器配置保持不动。
