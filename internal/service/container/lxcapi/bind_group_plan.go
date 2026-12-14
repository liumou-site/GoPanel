// bind_group_plan.go 绑定组合并计划的纯逻辑。
//
// 与容器配置读写分离，便于单测：输入容器现有绑定与组目标绑定，输出
// 需要新增 / 更新 / 跳过的条目，以及需要从配置中移除的源目录。
package lxcapi

import (
	"fmt"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// bindGroupPlan 一次绑定组应用对容器配置的变更计划。
type bindGroupPlan struct {
	Added         []containermodel.LXCBindMount
	Updated       []containermodel.LXCBindMount
	Skipped       []containermodel.LXCBindMount
	RemoveSources []string
}

// planBindGroupApply 合并现有绑定与组目标绑定，识别冲突。
//
// 规则：
//   - 同源同目标同模式：跳过，不改配置；
//   - 同源同目标不同模式：更新（移除旧行后按新模式追加）；
//   - 同源不同目标：冲突，要求先移除旧挂载；
//   - 目标已被其他源占用：冲突。
func planBindGroupApply(existing, desired []containermodel.LXCBindMount) (bindGroupPlan, error) {
	plan := bindGroupPlan{
		Added:         []containermodel.LXCBindMount{},
		Updated:       []containermodel.LXCBindMount{},
		Skipped:       []containermodel.LXCBindMount{},
		RemoveSources: []string{},
	}
	bySource := make(map[string]containermodel.LXCBindMount, len(existing))
	byTarget := make(map[string]string, len(existing))
	for _, bind := range existing {
		bySource[bind.Source] = bind
		byTarget[bind.Target] = bind.Source
	}
	for _, bind := range desired {
		if current, ok := bySource[bind.Source]; ok {
			if current.Target != bind.Target {
				return plan, fmt.Errorf(`目录 %s 已挂载到 %s，请先移除后再应用`, bind.Source, current.Target)
			}
			if current.ReadOnly == bind.ReadOnly {
				plan.Skipped = append(plan.Skipped, bind)
				continue
			}
			plan.Updated = append(plan.Updated, bind)
			plan.RemoveSources = append(plan.RemoveSources, bind.Source)
			continue
		}
		if owner, ok := byTarget[bind.Target]; ok && owner != bind.Source {
			return plan, fmt.Errorf(`目标路径 %s 已被 %s 占用`, bind.Target, owner)
		}
		plan.Added = append(plan.Added, bind)
		byTarget[bind.Target] = bind.Source
	}
	return plan, nil
}
