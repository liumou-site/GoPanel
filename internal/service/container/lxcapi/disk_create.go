// disk_create.go 创建容器时附带的数据磁盘目录与配置行。
package lxcapi

import (
	"fmt"
	"os"
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// prepareCreateDisks 创建容器时创建数据磁盘目录，返回告警。
func prepareCreateDisks(diskDir string, id int64, disks []containermodel.CreateDiskOptions) []string {
	warnings := []string{}
	for _, disk := range disks {
		diskName := strings.TrimSpace(disk.Name)
		if !validDiskName(diskName) {
			warnings = append(warnings, `磁盘名 `+diskName+` 非法，已跳过`)
			continue
		}
		path := containerDataDiskPathAt(diskDir, id, diskName)
		if err := os.MkdirAll(path, 0o750); err != nil { // #nosec G301 -- 容器私有卷目录。
			warnings = append(warnings, `创建磁盘 `+diskName+` 失败: `+err.Error())
			continue
		}
	}
	return warnings
}

// createDiskMountLines 返回创建配置中需要追加的磁盘挂载行。
func createDiskMountLines(diskDir string, id int64, disks []containermodel.CreateDiskOptions) []string {
	lines := []string{}
	for _, disk := range disks {
		if !disk.Attach {
			continue
		}
		diskName := strings.TrimSpace(disk.Name)
		if !validDiskName(diskName) {
			continue
		}
		target, err := normalizeDiskTarget(disk.Target)
		if err != nil {
			continue
		}
		path := containerDataDiskPathAt(diskDir, id, diskName)
		lines = append(lines, `lxc.mount.entry = `+diskMountEntry(path, target))
	}
	return lines
}

// validateCreateDisks 校验创建参数中的磁盘项。
func validateCreateDisks(disks []containermodel.CreateDiskOptions) error {
	seen := map[string]bool{}
	for _, disk := range disks {
		name := strings.TrimSpace(disk.Name)
		if !validDiskName(name) {
			return fmt.Errorf(`磁盘名 %q 非法`, disk.Name)
		}
		if seen[name] {
			return fmt.Errorf(`磁盘名 %s 重复`, name)
		}
		seen[name] = true
		if disk.Attach {
			if strings.Compare(strings.TrimSpace(disk.Target), ``) == 0 {
				return fmt.Errorf(`磁盘 %s 勾选挂载时必须填写容器内路径`, name)
			}
			if _, err := normalizeDiskTarget(disk.Target); err != nil {
				return err
			}
		}
	}
	return nil
}

func diskRootCleanup(id int64) {
	_ = removeContainerDiskRoot(id)
}

// diskRootCleanupAt 清理创建失败容器的实际磁盘目录（支持自定义存储根目录）。
func diskRootCleanupAt(diskRoot string) {
	_ = removeContainerDiskRootAt(diskRoot)
}
