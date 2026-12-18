// infra_clean_task.go 容器 / 网络 / 卷清理的后台任务化：批量删除并汇总释放空间。
//
// 与镜像清理同一套口径：同步删除会撞前端超时，改为创建任务中心任务并立即
// 返回任务 ID，前端弹窗与任务中心轮询即可看到逐条删除进度与最终释放空间。
package container

import (
	"context"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// infraCleanScope 单次容器 / 网络 / 卷清理任务（串行执行，闭包持有无竞态）。
// deleted / failed 由 deleteAll 就地累计 —— 释放量要在删除之后才能量出来，
// 计数与测量因此分成两步，而不是让测量回调顺带把结果算出来。
type infraCleanScope struct {
	svc        *Service
	kind       string
	items      []CleanInfraItem
	deleted    int
	failed     int
	failReason error // 删除步骤中断原因（上下文取消等），仅用于判定是否整体失败
}

// InfraCleanTask 创建容器 / 网络 / 卷清理后台任务并返回任务 ID。
func (s *Service) InfraCleanTask(kind string, ids []string) (string, error) {
	items := s.resolveCleanInfra(ids)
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

// resolveCleanInfra 把提交上来的标识转成任务条目。
//
// 这里**不再回查候选**（那等于再扫一遍引擎，用户刚在弹窗里看过同一批候选）：
// 删除动作本身带引擎兜底 —— 卷 / 网络 / 容器都不带 force，运行中的容器、仍被
// 引用的卷与网络会被引擎拒绝并计入失败原因，不会误删。大小恒为未知（-1），
// 实际释放量在删除前后用分层占用差值测量，不依赖候选里的读数。
func (s *Service) resolveCleanInfra(ids []string) []CleanInfraItem {
	seen := make(map[string]bool, len(ids))
	items := make([]CleanInfraItem, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if strings.Compare(id, ``) == 0 {
			continue
		}
		endpoint := ``
		// 聚合列表提交的标识形如「端点::资源标识」；纯标识（旧前端）保持默认引擎。
		if idx := strings.LastIndex(id, `::`); idx > 0 {
			endpoint, id = id[:idx], strings.TrimSpace(id[idx+2:])
		}
		if strings.Compare(id, ``) == 0 {
			continue
		}
		key := endpoint + `::` + id
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, CleanInfraItem{ID: id, Name: id, Endpoint: endpoint, SizeBytes: -1})
	}
	return items
}

// stepRemove 逐条删除容器 / 网络 / 卷；释放量按类型给真值，再写入结果汇总。
//
// 卷的释放量取自「删除前后本地占用差值」（measure），而不是候选里那条
// system df 的读数：卷在删除那一刻才真正回收，且差值天然等于本轮实际释放
// （ISSUE #140：清理页显示的是实际空间，不是估算）。容器 / 网络自身不单独占盘，
// 直接标记为「不计释放」，由 logInfraFreedSpace 说明缘由。
func (tc *infraCleanScope) stepRemove(ctx context.Context, r *tasksvc.Runner) error {
	space := tc.measure(ctx, r)
	tc.svc.logInfraFreedSpace(r, tc.kind, space)
	r.SetResult(`%s`, tc.summary(space))
	tc.svc.InvalidateInfo()
	if tc.failReason != nil {
		return tc.failReason
	}
	if tc.deleted == 0 {
		return fmt.Errorf(`全部 %d 个%s删除失败`, tc.failed, cleanKindLabel(tc.kind))
	}
	return nil
}

// measure 边删边量：可统计的类型取「删除前后本地占用差值」（这才是实际释放），
// 不可统计的类型（容器 / 网络本身不单独占盘）直接标记为不计。
func (tc *infraCleanScope) measure(ctx context.Context, r *tasksvc.Runner) SpaceResult {
	if !spaceMeasurable(tc.kind) {
		tc.failReason = tc.deleteAll(ctx, r)
		return SpaceResult{Unknown: true}
	}
	before, ok := layerSpace()
	if !ok {
		tc.failReason = tc.deleteAll(ctx, r)
		return SpaceResult{Unknown: true}
	}
	tc.failReason = tc.deleteAll(ctx, r)
	after, ok := layerSpace()
	if !ok {
		return SpaceResult{Unknown: true}
	}
	freed, ok := spaceFreed(before, after)
	return SpaceResult{Bytes: freed, Unknown: !ok}
}

// deleteAll 逐条删除并累计成功 / 失败数（步骤内串行，无竞态）。
func (tc *infraCleanScope) deleteAll(ctx context.Context, r *tasksvc.Runner) error {
	total := len(tc.items)
	for i := range tc.items {
		it := &tc.items[i]
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.Logf(`（%d/%d）删除%s %s`, i+1, total, cleanKindLabel(tc.kind), it.Name)
		// 引擎侧动作也进任务记录（容器 / 网络 / 卷各自的删除端点）
		r.Command(infraRemoveCommand(tc.kind, it.ID))
		if err := tc.svc.RemoveInfraAt(it.Endpoint, tc.kind, it.ID); err != nil {
			tc.failed++
			r.Logf(`⚠ 删除失败 %s：%s`, it.Name, err.Error())
			r.SetStepProgress(i+1, total)
			continue
		}
		tc.deleted++
		r.SetStepProgress(i+1, total)
	}
	return nil
}

// infraRemoveCommand 渲染一次删除资源的引擎请求（任务记录用）
func infraRemoveCommand(kind, id string) string {
	switch kind {
	case CleanKindNetwork:
		return `DELETE /networks/` + id + `（删除网络）`
	case CleanKindVolume:
		return `DELETE /volumes/` + id + `（删除卷）`
	default:
		return `DELETE /containers/` + id + `?force=1（删除容器）`
	}
}

// summary 结果文案：删除数 + 实际释放（或如实说明不计 / 无法统计）。
func (tc *infraCleanScope) summary(space SpaceResult) string {
	res := InfraCleanResult{Deleted: tc.deleted, Failed: tc.failed}
	return cleanInfraSummary(tc.kind, res, space)
}

// logInfraFreedSpace 说明释放空间的统计口径：容器与网络的磁盘占用由镜像 /
// 卷承载，引擎不单独上报；卷则给「删除前后本地占用差值」的真值。
func (s *Service) logInfraFreedSpace(r *tasksvc.Runner, kind string, space SpaceResult) {
	if !spaceMeasurable(kind) {
		r.Logf(`%s本身不单独占用磁盘（%s卷与镜像），本条不计入释放空间`,
			cleanKindLabel(kind), cleanKindLabel(kind))
	} else if space.Unknown {
		r.Logf(`⚠ 释放空间无法统计（引擎未上报分层占用），本次不报数字`)
	}
}

// cleanInfraSummary 任务结果文案：删除数、失败数与**实际释放**的空间。
func cleanInfraSummary(kind string, res InfraCleanResult, space SpaceResult) string {
	base := fmt.Sprintf(`清理完成：删除 %d 个%s`, res.Deleted, cleanKindLabel(kind))
	if spaceMeasurable(kind) {
		if space.Unknown {
			if res.Deleted > 0 {
				base += `，释放空间无法统计`
			}
		} else {
			base += fmt.Sprintf(`，释放 %s`, formatBytes(space.Bytes))
		}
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
	case CleanKindImage:
		return `镜像`
	case CleanKindNetwork:
		return `网络`
	case CleanKindVolume:
		return `卷`
	}
	return `资源`
}
