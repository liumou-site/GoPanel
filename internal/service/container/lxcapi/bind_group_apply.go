// bind_group_apply.go 把绑定组批量应用到容器配置。
//
// 一次应用只停一次容器：先合并出现有配置，再统一写入新增/更新的挂载行，
// 任一步失败就还原原配置并尽量恢复容器运行状态。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// ApplyContainerBindGroup 将一组绑定配置复制到指定容器。
func ApplyContainerBindGroup(name string, binds []containermodel.LXCBindMount) (containermodel.LXCBindGroupApplyResult, error) {
	lxcDiskMu.Lock()
	defer lxcDiskMu.Unlock()
	container, id, err := diskContainer(name)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	normalized, err := NormalizeBindGroupBinds(binds)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	for _, bind := range normalized {
		if bindSourceManaged(id, bind.Source) {
			return containermodel.LXCBindGroupApplyResult{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, bind.Source)
		}
	}
	existing, err := ListContainerBinds(container)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	plan, err := planBindGroupApply(existing, normalized)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	result := containermodel.LXCBindGroupApplyResult{
		Name: container, Added: plan.Added, Updated: plan.Updated, Skipped: plan.Skipped,
	}
	if len(plan.Added)+len(plan.Updated) == 0 {
		return result, nil
	}
	backup, err := readContainerConfigFile(container)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	wasRunning := wasRunningState(container)
	if err := applyBindGroupPlan(container, plan, backup, wasRunning); err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	result.Restarted = wasRunning
	return result, nil
}

// applyBindGroupPlan 执行一次停容器 → 写配置 → 启容器的流程。
func applyBindGroupPlan(name string, plan bindGroupPlan, backup string, wasRunning bool) error {
	if wasRunning {
		if _, err := runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	if err := writeBindGroupPlan(name, plan); err != nil {
		return rollbackBindGroup(name, backup, wasRunning, err)
	}
	if wasRunning {
		if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			return rollbackBindGroup(name, backup, wasRunning, fmt.Errorf(`应用绑定组后启动容器失败: %w`, err))
		}
	}
	return nil
}

// writeBindGroupPlan 按计划改写容器配置中的挂载行。
func writeBindGroupPlan(name string, plan bindGroupPlan) error {
	for _, source := range plan.RemoveSources {
		if err := removeMountLinesBySource(name, source); err != nil {
			return err
		}
	}
	writes := make([]containermodel.LXCBindMount, 0, len(plan.Updated)+len(plan.Added))
	writes = append(writes, plan.Updated...)
	writes = append(writes, plan.Added...)
	for _, bind := range writes {
		line := `lxc.mount.entry = ` + bindMountEntry(bind.Source, bind.Target, bind.ReadOnly)
		if err := appendMountLine(name, line); err != nil {
			return err
		}
	}
	return nil
}

// rollbackBindGroup 还原应用前的配置，并在容器原本运行时重新拉起。
func rollbackBindGroup(name, backup string, wasRunning bool, cause error) error {
	if err := restoreContainerConfigFile(name, backup); err != nil {
		return fmt.Errorf(`%w；回滚配置失败: %v`, cause, err)
	}
	restartContainerIf(name, wasRunning)
	return cause
}

// readContainerConfigFile 读取容器配置原始文本，用于失败回滚。
func readContainerConfigFile(name string) (string, error) {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名。
	data, err := os.ReadFile(path)
	if err != nil {
		return ``, fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	return string(data), nil
}

// restoreContainerConfigFile 还原容器配置文本。
func restoreContainerConfigFile(name, text string) error {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G306 G703 -- LXC 配置默认权限，路径由已校验容器名拼接。
	return os.WriteFile(path, []byte(text), 0o640)
}
