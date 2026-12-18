// container_remove_task.go 容器批量删除的后台任务化。
//
// 列表页的「批量删除」曾经在前端逐个 await container_action：选中几十个容器时，
// 请求必然撞上 15 秒前端超时，而服务端其实还在删 —— 用户以为失败，实际已在改。
// 改为创建任务中心任务并立即返回任务 ID：删除逐条推进，进度写任务日志，
// 前端弹窗轮询或随时到任务中心查看，关掉弹窗也不影响后台继续删。
//
// 删除口径与列表页单条删除保持一致（force=1）：运行中的容器也允许删除，
// 由引擎直接结束进程后再移除，避免「选中了却删不掉」。
package container

import (
	"context"
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ContainerRemoveItem 待删除容器（名称只用于日志与结果展示，删除按 ID）。
type ContainerRemoveItem struct {
	ID   string // 容器 ID（删除标识）
	Name string // 容器名（展示用）
}

// ContainerRemoveResult 批量删除计数。
type ContainerRemoveResult struct {
	Deleted int // 成功删除数
	Failed  int // 失败数
}

// containerRemoveScope 单次批量删除任务（步骤内串行执行，闭包持有无竞态）。
type containerRemoveScope struct {
	svc     *Service
	items   []ContainerRemoveItem
	deleted int
	failed  int
}

// ContainerRemoveTask 创建容器批量删除后台任务并返回任务 ID。
func (s *Service) ContainerRemoveTask(ids []string) (string, error) {
	if len(ids) == 0 {
		return ``, fmt.Errorf(`请选择要删除的容器`)
	}
	items := s.resolveRemoveContainers(ids)
	tc := &containerRemoveScope{svc: s, items: items}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeDocker,
		Operate: taskdata.OperateContainerRemove,
		Name:    fmt.Sprintf(`删除容器 [%d 个]`, len(items)),
		// 防重入：同一时间只允许一个批量删除任务，避免连点两次把列表外的容器也删掉
		ResourceUuid: `docker-container-remove`,
		ForceStop:    true, // 删除单个容器是瞬时动作，中途终止只会停住后续条目，无半成品
	}, tasksvc.Step{Name: `删除容器`, Fn: tc.stepRemove})
}

// resolveRemoveContainers 把 ID 补齐成带名称的待删条目：名称取自一次列表查询，
// 查不到的（例如刚被别处删掉）退回短 ID，删除时由引擎给出真实原因。
func (s *Service) resolveRemoveContainers(ids []string) []ContainerRemoveItem {
	names := s.containerNamesByID()
	seen := make(map[string]bool, len(ids))
	items := make([]ContainerRemoveItem, 0, len(ids))
	for _, id := range ids {
		if strings.Compare(id, ``) == 0 || seen[id] {
			continue // 空 ID 与重复项不入队：重复删除只会报「不存在」
		}
		seen[id] = true
		name := names[id]
		if strings.Compare(name, ``) == 0 {
			name = shortID(id)
		}
		items = append(items, ContainerRemoveItem{ID: id, Name: name})
	}
	return items
}

// containerNamesByID 查询「容器 ID → 名称」索引（含已停止容器；失败返回空表）。
func (s *Service) containerNamesByID() map[string]string {
	out := map[string]string{}
	// 用聚合列表补齐名称：被删容器可能来自其他用户的引擎端点，逐个端点查询
	// 也能顺带把「容器 ID → 端点」登记进路由索引，删除时无需再扫一遍。
	rows, err := s.ListContainers(``, true, ``)
	if err != nil {
		logger.Warn(`查询容器名称失败（继续按 ID 删除）`, zap.Error(err))
		return out
	}
	for i := range rows {
		out[rows[i].ID] = containerName([]string{rows[i].Name}, rows[i].ID)
	}
	return out
}

// stepRemove 逐条 force 删除容器并累计成功 / 失败数。
func (tc *containerRemoveScope) stepRemove(ctx context.Context, r *tasksvc.Runner) error {
	tc.deleteAll(ctx, r)
	res := ContainerRemoveResult{Deleted: tc.deleted, Failed: tc.failed}
	summary := containerRemoveSummary(res)
	r.SetResult(`%s`, summary)
	Svc.InvalidateInfo()
	if tc.deleted == 0 {
		return fmt.Errorf(`全部 %d 个容器删除失败`, tc.failed)
	}
	return nil
}

// deleteAll 串行删除：每条都进任务日志（事后要能核对到底删了哪些），
// 单条失败不中断后续条目 —— 批量删除的价值就是把能删的都删掉。
func (tc *containerRemoveScope) deleteAll(ctx context.Context, r *tasksvc.Runner) {
	total := len(tc.items)
	for i := range tc.items {
		it := &tc.items[i]
		if ctx.Err() != nil {
			return
		}
		r.Logf(`（%d/%d）删除容器 %s（%s）`, i+1, total, it.Name, shortID(it.ID))
		r.Command(containerRemoveCommand(it.ID))
		if err := tc.svc.RemoveContainerForce(ctx, it.ID); err != nil {
			tc.failed++
			r.Logf(`⚠ 删除失败 %s：%s`, it.Name, err.Error())
			r.SetStepProgress(i+1, total)
			continue
		}
		tc.deleted++
		tc.svc.DropContainerEgressByID(it.ID)
		r.SetStepProgress(i+1, total)
	}
}

// RemoveContainerForce 以 force 方式删除容器（运行中由引擎先结束进程再移除），
// ctx 取自任务上下文：强制终止任务时，正在进行的删除不会继续等待。
func (s *Service) RemoveContainerForce(ctx context.Context, id string) error {
	cli, err := s.clientForRef(id)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	reqCtx, cancel := context.WithTimeout(ctx, actionTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(reqCtx, id, client.ContainerRemoveOptions{Force: true}); err != nil {
		logger.Error(`删除容器失败`, zap.String(`id`, id), zap.Error(err))
		return err
	}
	logger.Info(`删除容器成功`, zap.String(`id`, id))
	return nil
}

// containerRemoveCommand 渲染一次删除的引擎请求（任务记录用）。
func containerRemoveCommand(id string) string {
	return `DELETE /containers/` + id + `?force=1（删除容器）`
}

// containerRemoveSummary 结果文案：成功 / 失败数；逐条失败原因在任务日志里，
// 任务结果列有长度上限，不在摘要里堆明细。
func containerRemoveSummary(res ContainerRemoveResult) string {
	base := fmt.Sprintf(`删除完成：成功 %d 个`, res.Deleted)
	if res.Failed > 0 {
		base += fmt.Sprintf(`，失败 %d 个（失败明细见任务日志）`, res.Failed)
	}
	return base
}
