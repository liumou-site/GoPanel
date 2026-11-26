// image_update.go 镜像更新检测与拉取更新任务。
//
// 检测原理：本地镜像的 RepoDigests 记录着上次拉取时的 manifest 摘要，
// 通过 daemon 的 distribution 接口查询远端仓库当前的 manifest 摘要，
// 两者不一致即视为有更新——与 `docker pull` 判定「Image is up to date」同源。
// 私有仓库的认证由 daemon 侧凭据（config.json）处理，面板不做二次配置。
package container

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// imageCheckTimeout 批量更新检测的整体超时（远端逐镜像查询，限流并发）。
const imageCheckTimeout = 60 * time.Second

// imageCheckConcurrency 更新检测的远端查询并发数（防注册表限流）。
const imageCheckConcurrency = 4

// imageUpdatePullTimeout 拉取更新阶段的整体超时（大镜像 + 慢网络放宽）。
const imageUpdatePullTimeout = 30 * time.Minute

// ImageUpdateCheck 单个镜像的更新检测结果。
type ImageUpdateCheck struct {
	ID           string `json:"id"`            // 镜像 ID
	Ref          string `json:"ref"`           // 检测引用（本地首个有效标签，无标签为空）
	HasUpdate    bool   `json:"has_update"`    // 远端摘要与本地不一致（可更新）
	LocalDigest  string `json:"local_digest"`  // 本地 manifest 摘要（sha256:…）
	RemoteDigest string `json:"remote_digest"` // 远端 manifest 摘要（sha256:…）
	Reason       string `json:"reason"`        // 无法检测 / 检测失败原因（检测成功时为空）
}

// CheckImagesUpdate 批量检测镜像更新（ids 为空时检测全部带标签镜像）。
// 单个镜像检测失败不阻断整体，失败原因写入该条目的 Reason。
func (s *Service) CheckImagesUpdate(ids []string) ([]ImageUpdateCheck, error) {
	ctx, cancel := withTimeout(imageCheckTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	result, err := cli.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		logger.Error(`查询镜像列表失败（更新检测）`, zap.Error(err))
		return nil, err
	}
	// ids 指定时按 ID 过滤；批量全检时跳过无标签镜像（无引用无法对比）
	filter := map[string]bool{}
	for _, id := range ids {
		filter[id] = true
	}
	pickID := len(ids) > 0
	type target struct {
		id, tag string
	}
	targets := make([]target, 0, len(result.Items))
	for _, img := range result.Items {
		if pickID && !filter[img.ID] {
			continue
		}
		tag := pickUpdateTag(img.RepoTags)
		if tag == `` {
			if pickID {
				targets = append(targets, target{id: img.ID})
			}
			continue
		}
		targets = append(targets, target{id: img.ID, tag: tag})
	}
	results := make([]ImageUpdateCheck, len(targets))
	var wg sync.WaitGroup
	sem := make(chan struct{}, imageCheckConcurrency)
	for i, tg := range targets {
		wg.Add(1)
		go func(i int, tg target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = checkImageUpdate(ctx, cli, tg.id, tg.tag)
		}(i, tg)
	}
	wg.Wait()
	return results, nil
}

// checkImageUpdate 对单个镜像执行远端摘要对比。
func checkImageUpdate(ctx context.Context, cli *client.Client, id, tag string) ImageUpdateCheck {
	res := checkImageRefUpdate(ctx, cli, tag, id)
	res.ID = id
	return res
}

// CheckImageRefUpdate 按镜像引用（如 nginx:latest）检测远端摘要是否与本地
// 已拉取摘要不同。供商店 Docker 应用更新判定复用：应用更新不再比较版本 tag，
// 只看镜像仓库里的 manifest 是否变化。
func (s *Service) CheckImageRefUpdate(ref string) (ImageUpdateCheck, error) {
	ctx, cancel := withTimeout(imageCheckTimeout)
	defer cancel()
	return s.CheckImageRefUpdateContext(ctx, ref)
}

// CheckImageRefUpdateContext 同 CheckImageRefUpdate，由调用方控制超时与取消。
// 商店列表需要更短的批量检测窗口，不能每个镜像各等 60 秒。
func (s *Service) CheckImageRefUpdateContext(ctx context.Context, ref string) (ImageUpdateCheck, error) {
	ref = strings.TrimSpace(ref)
	if ref == `` {
		return ImageUpdateCheck{}, errors.New(`镜像引用为空`)
	}
	cli, err := s.Client()
	if err != nil {
		return ImageUpdateCheck{}, err
	}
	return checkImageRefUpdate(ctx, cli, ref, ref), nil
}

// checkImageRefUpdate 远端摘要对比主体：ref 用于查询仓库，inspectRef 用于
// 读取本地镜像（镜像 ID 或同一引用均可用）。
func checkImageRefUpdate(ctx context.Context, cli *client.Client, ref, inspectRef string) ImageUpdateCheck {
	res := ImageUpdateCheck{Ref: ref}
	if ref == `` {
		res.Reason = `镜像引用为空，无法从仓库检测更新`
		return res
	}
	dist, err := cli.DistributionInspect(ctx, ref, client.DistributionInspectOptions{})
	if err != nil {
		logger.Warn(`查询远端镜像摘要失败`, zap.String(`ref`, ref), zap.Error(err))
		// 原样带出引擎错误：括号里的猜测（未登录 / 仓库不存在）只当提示，不能
		// 替代真实原因 —— 用户拿引擎原文才能自己判断到底怎么了
		res.Reason = fmt.Sprintf(`查询远端摘要失败，引擎原始错误：%v`, err)
		return res
	}
	res.RemoteDigest = dist.Descriptor.Digest.String()
	// 本地 RepoDigests 记录各仓库拉取时的摘要，任一与远端一致即最新
	inspect, err := cli.ImageInspect(ctx, inspectRef)
	if err != nil {
		res.Reason = `读取本地镜像摘要失败`
		return res
	}
	for _, rd := range inspect.RepoDigests {
		if d, ok := splitRepoDigest(rd); ok && d == res.RemoteDigest {
			res.LocalDigest = d
			return res
		}
	}
	if len(inspect.RepoDigests) == 0 {
		res.Reason = `本地镜像无仓库摘要（本地构建或导入），无法对比更新`
		return res
	}
	res.LocalDigest, _ = splitRepoDigest(inspect.RepoDigests[0])
	res.HasUpdate = true
	return res
}

// pickUpdateTag 选取用于检测 / 拉取的标签（首个非 <none> 标签）。
func pickUpdateTag(repoTags []string) string {
	for _, t := range repoTags {
		if t == `` || strings.HasPrefix(t, `<none>`) {
			continue
		}
		return t
	}
	return ``
}

// splitRepoDigest 从「repo@sha256:…」中取摘要部分。
func splitRepoDigest(repoDigest string) (string, bool) {
	_, d, found := strings.Cut(repoDigest, `@`)
	if !found || !strings.HasPrefix(d, `sha256:`) {
		return ``, false
	}
	return d, true
}

// imageUpdateContext 单次镜像更新任务的步骤间共享数据（闭包持有，串行执行无竞态）
type imageUpdateContext struct {
	svc   *Service
	tag   string // 拉取引用（本地首个有效标签）
	oldID string // 更新前的镜像 ID（用于对比与统计待重建容器）
}

// PullImageUpdateTask 创建「拉取镜像最新版本」的后台任务并返回任务 ID
// （弹窗 / 任务中心轮询进度）。同一镜像已有运行中的更新任务时防重入。
// 拉取必须用标签（ID 无法从仓库解析），无标签镜像直接拒绝。
func (s *Service) PullImageUpdateTask(id string) (string, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``, err
	}
	inspect, err := cli.ImageInspect(ctx, id)
	if err != nil {
		return ``, err
	}
	tag := pickUpdateTag(inspect.RepoTags)
	if tag == `` {
		return ``, errors.New(`镜像无标签（<none>），无法从仓库拉取更新`)
	}
	tc := &imageUpdateContext{svc: s, tag: tag, oldID: inspect.ID}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImageUpdate,
		Name:         fmt.Sprintf(`更新镜像 [%s]`, tag),
		ResourceUuid: inspect.ID, // 镜像按 ID 唯一，作为防重入粒度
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
	cli, err := tc.svc.Client()
	if err != nil {
		return err
	}
	// 失败原样带回引擎的话：不在这里另造一句「拉取失败，请检查……」——
	// 用户要的是引擎到底说了什么
	if err := pullViaMirror(pullCtx, cli, tc.tag, r); err != nil {
		r.Logf(`✖ 拉取 %s 未成功，原始错误：%v`, tc.tag, err)
		return fmt.Errorf(`拉取镜像 %s 失败，引擎原始响应：%v`, tc.tag, err)
	}
	inspect, err := cli.ImageInspect(pullCtx, tc.tag)
	if err != nil {
		return fmt.Errorf(`拉取后读取镜像失败: %v`, err)
	}
	// 「有没有更新」只说可核实的部分：镜像 ID 变没变 + 引擎原文。
	// 变没变是事实，是否「最新版本」由引擎的 "Image is up to date" 自己说。
	if inspect.ID == tc.oldID {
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

// countContainersOnImage 统计引用指定镜像的容器（含已停止）。
func countContainersOnImage(ctx context.Context, cli *client.Client, imageID string) int {
	result, err := cli.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: client.Filters{}.Add(`ancestor`, imageID),
	})
	if err != nil {
		logger.Warn(`统计旧镜像容器失败`, zap.String(`id`, imageID), zap.Error(err))
		return 0
	}
	return len(result.Items)
}

// shortImageID 镜像 ID 缩写（sha256:64 位截取前 12 位）。
func shortImageID(id string) string {
	if id == `` {
		return ``
	}
	if rest, ok := strings.CutPrefix(id, `sha256:`); ok {
		id = rest
	}
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}
