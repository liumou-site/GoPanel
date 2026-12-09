// image_update.go 镜像更新检测与拉取更新任务。
//
// 检测原理：本地镜像的 RepoDigests 记录着上次拉取时的 manifest 摘要，
// 通过 daemon 的 distribution 接口查询远端仓库当前的 manifest 摘要，
// 两者不一致即视为有更新——与 `docker pull` 判定「Image is up to date」同源。
//
// 私有仓库的认证不走 daemon config.json：按镜像 host 匹配面板已保存的
// 仓库凭据，并把 X-Registry-Auth 传给 distribution inspect；拉取更新
// 同样复用 registry_auth.go 的凭据解析与登录。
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
	Engine       string `json:"engine,omitempty"`
	Owner        string `json:"owner,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
}

// CheckImagesUpdate 批量检测镜像更新（ids 为空时检测全部带标签镜像）。
// 单个镜像检测失败不阻断整体，失败原因写入该条目的 Reason。
func (s *Service) CheckImagesUpdate(ids []string) ([]ImageUpdateCheck, error) {
	return s.CheckImagesUpdateAt(``, ids)
}

// CheckImagesUpdateAt 在指定引擎端点上批量检测镜像更新；endpoint 为空时
// 使用默认引擎。聚合列表按 engine 分组调用，结果带 endpoint 供前端对号。
func (s *Service) CheckImagesUpdateAt(endpoint string, ids []string) ([]ImageUpdateCheck, error) {
	ctx, cancel := withTimeout(imageCheckTimeout)
	defer cancel()
	engineTarget, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	cli, err := engineTarget.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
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
		if strings.Compare(tag, ``) == 0 {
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
			auth, aerr := s.registryAuthForImageAt(engineTarget.Endpoint, tg.tag)
			if aerr != nil {
				results[i] = ImageUpdateCheck{ID: tg.id, Ref: tg.tag, Reason: aerr.Error(), Engine: engineTarget.Kind, Owner: engineTarget.Owner, Endpoint: engineTarget.Endpoint}
				return
			}
			results[i] = checkImageUpdate(ctx, cli, imageUpdateTarget(tg), registryAuthForRef(auth, tg.tag))
			results[i].Engine = engineTarget.Kind
			results[i].Owner = engineTarget.Owner
			results[i].Endpoint = engineTarget.Endpoint
		}(i, tg)
	}
	wg.Wait()
	return results, nil
}

// imageUpdateTarget 本地镜像标识与用于远端查询的 tag。
type imageUpdateTarget struct {
	id  string
	tag string
}

// checkImageUpdate 对单个镜像执行远端摘要对比。
func checkImageUpdate(ctx context.Context, cli *client.Client, target imageUpdateTarget, registryAuth string) ImageUpdateCheck {
	res := checkImageRefUpdate(ctx, cli, imageRefTarget{ref: target.tag, inspectRef: target.id}, registryAuth)
	res.ID = target.id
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
	if strings.Compare(ref, ``) == 0 {
		return ImageUpdateCheck{}, errors.New(`镜像引用为空`)
	}
	cli, err := s.Client()
	if err != nil {
		return ImageUpdateCheck{}, err
	}
	defer func() { _ = cli.Close() }()
	auth, err := s.registryAuthForImageAt(``, ref)
	if err != nil {
		return ImageUpdateCheck{}, err
	}
	return checkImageRefUpdate(ctx, cli, imageRefTarget{ref: ref, inspectRef: ref}, registryAuthForRef(auth, ref)), nil
}

// imageRefTarget 远端查询引用与本地 inspect 引用（镜像 ID 或同一引用）。
type imageRefTarget struct {
	ref        string
	inspectRef string
}

// checkImageRefUpdate 远端摘要对比主体：ref 用于查询仓库，inspectRef 用于
// 读取本地镜像（镜像 ID 或同一引用均可用）。
func checkImageRefUpdate(ctx context.Context, cli *client.Client, target imageRefTarget, registryAuth string) ImageUpdateCheck {
	ref := target.ref
	res := ImageUpdateCheck{Ref: ref}
	if strings.Compare(ref, ``) == 0 {
		res.Reason = `镜像引用为空，无法从仓库检测更新`
		return res
	}
	dist, err := cli.DistributionInspect(ctx, ref, client.DistributionInspectOptions{EncodedRegistryAuth: registryAuth})
	if err != nil {
		logger.Warn(`查询远端镜像摘要失败`, zap.String(`ref`, ref), zap.Error(err))
		// 原样带出引擎错误：括号里的猜测（未登录 / 仓库不存在）只当提示，不能
		// 替代真实原因 —— 用户拿引擎原文才能自己判断到底怎么了
		res.Reason = fmt.Sprintf(`查询远端摘要失败，引擎原始错误：%v`, err)
		return res
	}
	res.RemoteDigest = dist.Descriptor.Digest.String()
	// 本地 RepoDigests 记录各仓库拉取时的摘要，任一与远端一致即最新
	inspect, err := cli.ImageInspect(ctx, target.inspectRef)
	if err != nil {
		res.Reason = `读取本地镜像摘要失败`
		return res
	}
	for _, rd := range inspect.RepoDigests {
		if d, ok := splitRepoDigest(rd); ok && strings.Compare(d, res.RemoteDigest) == 0 {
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
		if strings.Compare(t, ``) == 0 || strings.HasPrefix(t, `<none>`) {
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
	if strings.Compare(id, ``) == 0 {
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
