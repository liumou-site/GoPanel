// store_repo_sync_task.go 仓库源同步的后台任务化。
//
// 同步单个源最多 4 次尝试、每次 120 秒，多个源逐个串行——整条链路可能跑
// 好几分钟，放在 HTTP 请求里会被前端 15 秒超时掐断（请求断了服务端虽然还在
// 跑，用户却看到失败且无从查看进度）。这里把同步交给任务中心：接口只创建
// 任务并返回 task_id，前端轮询步骤 / 进度 / 日志，关掉页面也不影响执行。
//
// 多源同步沿用「单源失败不阻断其余源」的语义：失败步骤记进任务日志，最后
// 汇总步骤统一报错；取消在步骤边界与单次请求内生效（同步链路吃父 ctx）。
package service

import (
	"context"
	"fmt"
	"strconv"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// SyncRepoTasks 创建仓库同步任务并立即返回任务 ID。
// id > 0 只同步指定仓库源，id == 0 同步全部启用的源。
// 同一资源已有运行中的同步任务时返回 tasksvc.ErrTaskRunning（防重入）。
func (s *StoreService) SyncRepoTasks(id uint) (string, error) {
	var repos []*storedata.Repo
	resource := `all`
	name := `同步全部应用仓库`
	if id > 0 {
		repo, err := s.ListReposByID(id)
		if err != nil {
			return ``, err
		}
		repos = []*storedata.Repo{repo}
		resource = strconv.FormatUint(uint64(id), 10)
		name = fmt.Sprintf(`同步 [%s]`, repo.Name)
	} else {
		var err error
		repos, err = storereporepo.New().ListEnabled()
		if err != nil {
			return ``, err
		}
	}

	var (
		apps     int
		failures []string
	)
	steps := make([]tasksvc.Step, 0, len(repos)+1)
	for _, item := range repos {
		repo := item
		steps = append(steps, tasksvc.Step{
			Name: fmt.Sprintf(`同步 [%s]`, repo.Name),
			Fn: func(ctx context.Context, runner *tasksvc.Runner) error {
				count, err := s.syncRepoWithContext(ctx, repo, runner.Logf)
				if err != nil {
					if ctx.Err() != nil {
						return err // 取消 / 终止：由任务执行器记为 canceled
					}
					runner.Logf(`✖ 仓库 %s 同步失败：%v`, repo.Name, err)
					failures = append(failures, fmt.Sprintf(`%s: %v`, repo.Name, err))
					return nil // 单源失败不阻断其余源
				}
				apps += count
				runner.Logf(`✔ 仓库 %s 同步完成，共 %d 个应用`, repo.Name, count)
				return nil
			},
		})
	}
	steps = append(steps, tasksvc.Step{
		Name: `汇总同步结果`,
		Fn: func(_ context.Context, runner *tasksvc.Runner) error {
			if len(failures) > 0 {
				return fmt.Errorf(`%d/%d 个仓库源同步失败：%v`, len(failures), len(repos), failures)
			}
			runner.SetResult(`同步完成，共 %d 个应用（%d 个仓库源）`, apps, len(repos))
			return nil
		},
	})
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateRepoSync,
		Name:         name,
		ResourceUuid: `repo-sync-` + resource,
		ForceStop:    true, // 同步只是刷新缓存，中断后可重新同步，属无害任务
	}, steps...)
}
