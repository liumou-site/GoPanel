// create_bind.go 创建容器时的宿主机目录绑定挂载参数校验与配置行生成。
package lxcapi

import (
	"fmt"
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// validateCreateBinds 校验创建参数中的绑定挂载项，并与附加磁盘目标路径去重。
func validateCreateBinds(binds []containermodel.LXCBindMount, disks []containermodel.CreateDiskOptions) error {
	sources := map[string]bool{}
	targets := map[string]string{}
	for _, disk := range disks {
		if !disk.Attach {
			continue
		}
		if target, err := normalizeDiskTarget(disk.Target); err == nil {
			targets[target] = `附加磁盘 ` + strings.TrimSpace(disk.Name)
		}
	}
	for _, bind := range binds {
		source, err := normalizeBindSource(bind.Source, true)
		if err != nil {
			return err
		}
		if sources[source] {
			return fmt.Errorf(`宿主机目录 %s 重复挂载`, source)
		}
		sources[source] = true
		target, err := normalizeDiskTarget(bind.Target)
		if err != nil {
			return err
		}
		if owner, exists := targets[target]; exists {
			return fmt.Errorf(`目标路径 %s 已被%s占用`, target, owner)
		}
		targets[target] = `绑定目录 ` + source
	}
	return nil
}

// createBindMountLines 返回创建配置中需要追加的绑定挂载行。
func createBindMountLines(binds []containermodel.LXCBindMount) []string {
	lines := make([]string, 0, len(binds))
	for _, bind := range binds {
		source, err := normalizeBindSource(bind.Source, true)
		if err != nil {
			continue
		}
		target, err := normalizeDiskTarget(bind.Target)
		if err != nil {
			continue
		}
		lines = append(lines, `lxc.mount.entry = `+bindMountEntry(source, target, bind.ReadOnly))
	}
	return lines
}
