// infra_clean_task.go 容器 / 网络 / 卷清理的后台任务化：批量删除并汇总释放空间。
//
// 与镜像清理同一套口径：同步删除会撞前端超时，改为创建任务中心任务并立即
// 返回任务 ID，前端弹窗与任务中心轮询即可看到逐条删除进度与最终释放空间。
package docker

import (
	"context"
	"fmt"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
)

// infraCleanScope 单次容器 / 网络 / 卷清理任务（串行执行，闭包持有无竞态）。
type infraCleanScope struct {
	svc   *Service
	kind  string
	items []CleanInfraItem // 待删对象（含大小，用于汇总释放空间）
}

// InfraCleanTask 创建容器 / 网络 / 卷清理后台任务并返回任务 ID。
func (s *Service) InfraCleanTask(kind string, ids []string) (string, error) {
	items, err := s.resolveCleanInfra(kind, ids)
	if err != nil {
		return ``, err
	}
	if len(items) == 0 {
		return ``, fmt.Errorf(`没有符合条件的可清理%s`, cleanKindLabel(kind))
	}
	tc := &infraCleanScope{svc: s, kind: kind, items: items}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeDocker,
		Operate: taskdata.OperateInfraClean,
		Name:    fmt.Sprintf(`清理%s [%d 个]`, cleanKindLabel(kind), len(items)),
	}, tasksvc.Step{Name: `删除资源`, Fn: tc.stepRemove})
}

// resolveCleanInfra 归集待删对象：从候选里按 ID 命中，大小取自候选查询结果
// （删除后无法再统计）；候选查询遗漏的 ID 补齐为大小未知的条目。
func (s *Service) resolveCleanInfra(kind string, ids []string) ([]CleanInfraItem, error) {
	candidates, err := s.ListCleanInfra(kind)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	items := make([]CleanInfraItem, 0, len(ids))
	for i := range candidates {
		c := &candidates[i]
		if wanted[c.ID] {
			items = append(items, *c)
			delete(wanted, c.ID)
		}
	}
	for _, id := range ids {
		if wanted[id] {
			items = append(items, CleanInfraItem{ID: id, Name: id, SizeBytes: -1})
		}
	}
	return items, nil
}

// stepRemove 逐条删除容器 / 网络 / 卷并累计释放空间，写入任务结果汇总。
func (tc *infraCleanScope) stepRemove(ctx context.Context, r *tasksvc.Runner) error {
	res := InfraCleanResult{}
	var freed int64
	total := len(tc.items)
	for i := range tc.items {
		it := &tc.items[i]
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.Logf(`（%d/%d）删除%s %s`, i+1, total, cleanKindLabel(tc.kind), it.Name)
		if err := tc.svc.RemoveInfra(tc.kind, it.ID); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, it.ID+": "+err.Error())
			r.Logf(`⚠ 删除失败：%s`, err.Error())
			continue
		}
		res.Deleted++
		if it.SizeBytes > 0 {
			freed += it.SizeBytes
		}
	}
	tc.svc.logInfraFreedSpace(r, tc.kind, freed)
	r.SetResult(`%s`, cleanInfraSummary(tc.kind, res, freed))
	if res.Deleted == 0 {
		return fmt.Errorf(`全部 %d 个%s删除失败`, res.Failed, cleanKindLabel(tc.kind))
	}
	return nil
}

// logInfraFreedSpace 说明释放空间的统计口径：容器与网络的磁盘占用由镜像 /
// 卷承载，引擎不单独上报，故仅卷给出释放量；这里如实说明，不给假数字。
func (s *Service) logInfraFreedSpace(r *tasksvc.Runner, kind string, freed int64) {
	switch kind {
	case CleanKindVolume:
		r.Logf(`已释放卷占用：%s`, formatBytes(freed))
	default:
		r.Logf(`%s本身不单独占用磁盘（%s卷与镜像），本条不计入释放空间`,
			cleanKindLabel(kind), cleanKindLabel(kind))
	}
}

// cleanInfraSummary 任务结果文案：删除数、失败数与释放空间。
func cleanInfraSummary(kind string, res InfraCleanResult, freed int64) string {
	base := fmt.Sprintf(`清理完成：删除 %d 个%s`, res.Deleted, cleanKindLabel(kind))
	if kind == CleanKindVolume {
		base += fmt.Sprintf(`，释放 %s`, formatBytes(freed))
	}
	if res.Failed > 0 {
		base += fmt.Sprintf(`，失败 %d 个`, res.Failed)
	}
	return base
}

// cleanKindLabel 清理对象中文名（任务标题与结果文案用）。
func cleanKindLabel(kind string) string {
	switch kind {
	case CleanKindContainer:
		return `容器`
	case CleanKindNetwork:
		return `网络`
	case CleanKindVolume:
		return `卷`
	}
	return `资源`
}
