// bind_preview.go 目录绑定调整的只读预览。
//
// 预览复用执行路径的校验助手：只读取容器配置与运行状态，不写 lxc.mount.entry，
// 也不停止或启动容器。容器 ID 解析使用只读 resolver，避免预览时补写 ID 状态文件。
package lxcapi

import (
	"errors"
	"fmt"
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// containerResolver 解析容器名到面板数字 ID；执行用 diskContainer，预览用 previewContainer。
type containerResolver func(string) (string, int64, error)

// previewContainer 只读解析容器，不在 ID 状态文件缺失时补写。
func previewContainer(name string) (string, int64, error) {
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
	st, err := readContainerIDState()
	if err != nil {
		return ``, 0, err
	}
	return name, st.IDs[name], nil
}

// addBindPlan 新增 / 切换读写模式的只读变更计划。
type addBindPlan struct {
	Name        string
	Source      string
	Target      string
	ReadOnly    bool
	Current     *containermodel.LXCBindMount
	Action      string
	WouldChange bool
}

// removeBindPlan 移除一条绑定的只读变更计划。
type removeBindPlan struct {
	Name     string
	Source   string
	Target   string
	ReadOnly bool
}

// prepareAddBind 校验新增 / 切换读写参数并形成计划，执行与预览共用。
func prepareAddBind(opt containermodel.LXCBindMountAddOptions, resolve containerResolver) (addBindPlan, error) {
	name, id, err := resolve(opt.Name)
	if err != nil {
		return addBindPlan{}, err
	}
	source, err := normalizeBindSource(opt.Source, true)
	if err != nil {
		return addBindPlan{}, err
	}
	if bindSourceManagedForContainer(name, id, source) {
		return addBindPlan{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, source)
	}
	target, err := normalizeDiskTarget(opt.Target)
	if err != nil {
		return addBindPlan{}, err
	}
	plan := addBindPlan{Name: name, Source: source, Target: target, ReadOnly: opt.ReadOnly}
	cfg := readContainerConfig(name)
	if currentTarget, mounted := diskMountTargetInConfig(cfg, source); mounted {
		if currentTarget != target {
			return addBindPlan{}, fmt.Errorf(`目录 %s 已挂载到 %s，请先移除`, source, currentTarget)
		}
		currentRO := mountEntryReadOnly(cfg, source)
		current := containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: currentRO}
		plan.Current = &current
		if currentRO == opt.ReadOnly {
			plan.Action = `nochange`
			return plan, nil
		}
		plan.Action = `update`
		plan.WouldChange = true
		return plan, nil
	}
	if targetInUse(cfg, source, target) {
		return addBindPlan{}, fmt.Errorf(`目标路径 %s 已被其他挂载占用`, target)
	}
	plan.Action = `add`
	plan.WouldChange = true
	return plan, nil
}

// prepareRemoveBind 校验移除参数并形成计划，执行与预览共用。
func prepareRemoveBind(opt containermodel.LXCBindMountRemoveOptions, resolve containerResolver) (removeBindPlan, error) {
	name, id, err := resolve(opt.Name)
	if err != nil {
		return removeBindPlan{}, err
	}
	source, err := normalizeBindSource(opt.Source, false)
	if err != nil {
		return removeBindPlan{}, err
	}
	if bindSourceManagedForContainer(name, id, source) {
		return removeBindPlan{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, source)
	}
	cfg := readContainerConfig(name)
	target, mounted := diskMountTargetInConfig(cfg, source)
	if !mounted {
		return removeBindPlan{}, fmt.Errorf(`目录 %s 没有绑定到容器 %s`, source, name)
	}
	return removeBindPlan{
		Name: name, Source: source, Target: target, ReadOnly: mountEntryReadOnly(cfg, source),
	}, nil
}

// PreviewContainerBind 预览新增 / 切换读写 / 移除一条目录绑定。
func PreviewContainerBind(opt containermodel.LXCBindPreviewOptions) (containermodel.LXCBindPreviewResult, error) {
	switch opt.Action {
	case `add`:
		plan, err := prepareAddBind(containermodel.LXCBindMountAddOptions{
			Name: opt.Name, Source: opt.Source, Target: opt.Target, ReadOnly: opt.ReadOnly,
		}, previewContainer)
		if err != nil {
			return containermodel.LXCBindPreviewResult{}, err
		}
		desired := containermodel.LXCBindMount{Source: plan.Source, Target: plan.Target, ReadOnly: plan.ReadOnly}
		return containermodel.LXCBindPreviewResult{
			Name: plan.Name, Action: plan.Action, Current: plan.Current, Desired: &desired,
			WouldChange: plan.WouldChange, WouldRestart: plan.WouldChange && wasRunningState(plan.Name),
		}, nil
	case `remove`:
		plan, err := prepareRemoveBind(containermodel.LXCBindMountRemoveOptions{
			Name: opt.Name, Source: opt.Source,
		}, previewContainer)
		if err != nil {
			return containermodel.LXCBindPreviewResult{}, err
		}
		current := containermodel.LXCBindMount{Source: plan.Source, Target: plan.Target, ReadOnly: plan.ReadOnly}
		return containermodel.LXCBindPreviewResult{
			Name: plan.Name, Action: `remove`, Current: &current,
			WouldChange: true, WouldRestart: wasRunningState(plan.Name),
		}, nil
	default:
		return containermodel.LXCBindPreviewResult{}, fmt.Errorf(`不支持的预览操作: %s`, opt.Action)
	}
}

// groupApplyPlan 绑定组应用的只读变更计划，执行与预览共用。
type groupApplyPlan struct {
	Container string
	Plan      bindGroupPlan
}

// prepareBindGroupApply 校验绑定组并形成合并计划，不写配置、不控制容器。
func prepareBindGroupApply(name string, binds []containermodel.LXCBindMount, resolve containerResolver) (groupApplyPlan, error) {
	container, id, err := resolve(name)
	if err != nil {
		return groupApplyPlan{}, err
	}
	normalized, err := NormalizeBindGroupBinds(binds)
	if err != nil {
		return groupApplyPlan{}, err
	}
	for _, bind := range normalized {
		if bindSourceManagedForContainer(container, id, bind.Source) {
			return groupApplyPlan{}, fmt.Errorf(`%s 属于面板管理的容器磁盘目录，请使用“磁盘管理”`, bind.Source)
		}
	}
	existing, err := ListContainerBinds(container)
	if err != nil {
		return groupApplyPlan{}, err
	}
	plan, err := planBindGroupApply(existing, normalized)
	if err != nil {
		return groupApplyPlan{}, err
	}
	return groupApplyPlan{Container: container, Plan: plan}, nil
}

// PreviewBindGroupApply 预览把绑定组应用到容器时的变更。
func PreviewBindGroupApply(name string, binds []containermodel.LXCBindMount) (containermodel.LXCBindGroupApplyPreviewResult, error) {
	prepared, err := prepareBindGroupApply(name, binds, previewContainer)
	if err != nil {
		return containermodel.LXCBindGroupApplyPreviewResult{}, err
	}
	plan := prepared.Plan
	wouldChange := len(plan.Added)+len(plan.Updated) > 0
	return containermodel.LXCBindGroupApplyPreviewResult{
		Name: prepared.Container, Added: plan.Added, Updated: plan.Updated, Skipped: plan.Skipped,
		RemoveSources: plan.RemoveSources, WouldChange: wouldChange,
		WouldRestart: wouldChange && wasRunningState(prepared.Container),
	}, nil
}
