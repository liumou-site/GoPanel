package container

import (
	"context"
	"errors"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// imageUpdateContext 单次镜像更新任务的步骤间共享数据（闭包持有，串行执行无竞态）
type imageUpdateContext struct {
	svc      *Service
	tag      string // 拉取引用（本地首个有效标签）
	oldID    string // 更新前的镜像 ID（用于对比与统计待重建容器）
	endpoint string // 目标引擎端点；空为默认引擎
}

// PullImageUpdateTask 创建「拉取镜像最新版本」的后台任务并返回任务 ID
// （弹窗 / 任务中心轮询进度）。同一镜像已有运行中的更新任务时防重入。
// 拉取必须用标签（ID 无法从仓库解析），无标签镜像直接拒绝。
func (s *Service) PullImageUpdateTask(id string) (string, error) {
	return s.PullImageUpdateTaskAt(``, id)
}

// PullImageUpdateTaskAt 在指定引擎端点上创建镜像更新任务；聚合列表必须
// 按行 endpoint 路由，否则会把 Podman 的更新任务跑到 Docker 上。
func (s *Service) PullImageUpdateTaskAt(endpoint, id string) (string, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return ``, err
	}
	cli, err := target.client()
	if err != nil {
		return ``, err
	}
	defer func() { _ = cli.Close() }()
	inspect, err := cli.ImageInspect(ctx, id)
	if err != nil {
		return ``, err
	}
	tag := pickUpdateTag(inspect.RepoTags)
	if strings.Compare(tag, ``) == 0 {
		return ``, errors.New(`镜像无标签（<none>），无法从仓库拉取更新`)
	}
	tc := &imageUpdateContext{svc: s, tag: tag, oldID: inspect.ID, endpoint: target.Endpoint}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeDocker,
		Operate: taskdata.OperateImageUpdate,
		Name:    fmt.Sprintf(`更新镜像 [%s]`, tag),
		// 防重入粒度必须带端点：不同引擎可能出现相同镜像 ID。
		ResourceUuid: target.Endpoint + `#` + inspect.ID,
		OnFinish: func(*taskdata.Task) {
			Svc.InvalidateInfo()
		},
	}, tasksvc.Step{Name: `拉取最新镜像`, Fn: tc.stepPull})
}

// stepPull 拉取最新镜像（逐层实时进度），完成后对比前后镜像 ID，
// 统计仍引用旧镜像的容器数并写入任务结果。
func (tc *imageUpdateContext) stepPull(ctx context.Context, r *tasksvc.Runner) error {
	pullCtx, cancel := context.WithTimeout(ctx, imageUpdatePullTimeout)
	defer cancel()
	target, err := resolveEngineTarget(tc.endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	// 失败原样带回引擎的话：不在这里另造一句「拉取失败，请检查……」——
	// 用户要的是引擎到底说了什么
	if err := tc.svc.pullViaMirror(pullCtx, cli, tc.tag, r); err != nil {
		r.Logf(`✖ 拉取 %s 未成功，原始错误：%v`, tc.tag, err)
		return fmt.Errorf(`拉取镜像 %s 失败，引擎原始响应：%v`, tc.tag, err)
	}
	inspect, err := cli.ImageInspect(pullCtx, tc.tag)
	if err != nil {
		return fmt.Errorf(`拉取后读取镜像失败: %v`, err)
	}
	// 「有没有更新」只说可核实的部分：镜像 ID 变没变 + 引擎原文。
	// 变没变是事实，是否「最新版本」由引擎的 "Image is up to date" 自己说。
	if strings.Compare(inspect.ID, tc.oldID) == 0 {
		r.Logf(`镜像 ID 未变化：%s（引擎判定无更新，原文见上方 Status 行）`, shortImageID(inspect.ID))
		r.SetResult(`%s 镜像 ID 未变化（%s），引擎未返回新的镜像层`, tc.tag, shortImageID(inspect.ID))
		return nil
	}
	r.Logf(`镜像 ID 已变化：%s → %s`, shortImageID(tc.oldID), shortImageID(inspect.ID))
	if stale := countContainersOnImage(pullCtx, cli, tc.oldID); stale > 0 {
		r.Logf(`⚠ %d 个容器仍使用旧镜像，需重建容器后才会生效（编排项目请走「编排更新」）`, stale)
		r.SetResult(`%s 镜像 ID 已变化：%s → %s，%d 个容器待重建`,
			tc.tag, shortImageID(tc.oldID), shortImageID(inspect.ID), stale)
		return nil
	}
	r.SetResult(`%s 镜像 ID 已变化：%s → %s`, tc.tag, shortImageID(tc.oldID), shortImageID(inspect.ID))
	return nil
}
