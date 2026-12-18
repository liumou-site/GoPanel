// image_pull_race.go 并行多站拉取：同时向多个镜像站发起 pull，首个成功者
// 胜出，其余立即取消并清理它们的临时标签。
//
// 背景（mirrorbench 实测 guacamole/guacd:latest，230MB，隔离冷启动）：
// 单个镜像站之间的差异主要不在带宽，而在「能不能连上 / 是否被限流」。
// 串行兜底会卡在首个站点上（最慢一轮 3m53s），并行竞速则让先就绪的站点
// 直接落地（5.9s）。Docker 引擎按层并发下载，多个引用指向同一镜像时层
// 下载也会合并，因此并行竞速不会成倍浪费带宽。
//
// 只对「跟随系统设置」的拉取生效：用户在拉取弹窗里显式选的镜像站属于
// 明确指定，仍然单站拉取；非 Docker Hub 镜像镜像站不代理，同样走直连。
package container

import (
	"context"
	"fmt"
	"strings"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

const (
	// pullRaceMaxMirrors 并行竞速的站点上限：再多只是增加连接与带宽浪费。
	pullRaceMaxMirrors = 3
)

// pullSitesParams 一次多站拉取的入参（并行竞速 / 串行兜底共用）。
type pullSitesParams struct {
	ctx     context.Context   // 任务上下文（取消即中止全部站点）
	cli     *client.Client    // 引擎客户端
	image   string            // 正式引用（拉完要改回到的那个）
	mirrors []string          // 候选镜像站（主机[:端口]，已去重）
	runner  *tasksvc.Runner   // 任务日志
	auth    *registryAuthInfo // 与正式引用匹配的仓库凭据（站不同则不携带）
}

// isDockerHubImage 引用是否走 Docker Hub（镜像站只代理 Hub；显式 docker.io
// 与省略主机名的写法都算）。
func isDockerHubImage(image string) bool {
	ref, ok := parseImageRef(strings.TrimSpace(image))
	return ok && (strings.Compare(ref.host, ``) == 0 || isDockerHubHost(ref.host))
}

// PanelPullMirrors 面板加速实际使用的镜像池（主机[:端口]，按尝试顺序）：
//   - 用户手动维护过（Custom=true）：严格按池内列表，不再混入自动站点，
//     增删行为与页面展示保持一致；
//   - 未手动维护：取「在线 + 免登录」的自动站点。
//
// 并行竞速与串行兜底都按这份列表工作。
func PanelPullMirrors() []string {
	cfg := containersvc.ImageMirrorGet()
	if cfg.Custom {
		return cfg.Mirrors
	}
	return AutoMirrorSites(pullRaceMaxMirrors)
}

// PanelPullMirrorsFrom 同 PanelPullMirrors，但复用一次已获取的加速源列表，
// 供接口层避免为取自动站点再触发一次上游请求。
func PanelPullMirrorsFrom(items []MirrorSource) []string {
	cfg := containersvc.ImageMirrorGet()
	if cfg.Custom {
		return cfg.Mirrors
	}
	return autoMirrorSitesFrom(items, pullRaceMaxMirrors)
}

// pullViaMirrorRace 并行向多个镜像站拉取，首个成功者落地为正式引用。
func pullViaMirrorRace(p *pullSitesParams) error {
	raceCtx, cancelRace := context.WithCancel(p.ctx)
	defer cancelRace()

	type outcome struct {
		mirror string
		ref    string
		err    error
	}
	ch := make(chan outcome, len(p.mirrors))
	started := make([]string, 0, len(p.mirrors))
	for _, mirror := range p.mirrors {
		ref, ok := mirrorImageRef(mirror, p.image)
		if !ok {
			continue
		}
		started = append(started, mirror)
		go func(mirror, ref string) {
			logger := &prefixedProgress{inner: p.runner, prefix: mirror}
			ch <- outcome{mirror: mirror, ref: ref, err: pullImageWithProgress(raceCtx, p.cli, pullTarget{image: ref, registryAuth: registryAuthForRef(p.auth, ref)}, logger)}
		}(mirror, ref)
	}
	if len(started) == 0 {
		return fmt.Errorf(`镜像 %s 无可用镜像站候选`, p.image)
	}
	p.runner.Logf(`并行尝试 %d 个镜像站拉取 %s：%s`, len(started), p.image, strings.Join(started, `、`))

	var winner *outcome
	var firstErr error
	for range started {
		o := <-ch // 取消后其余站点会很快返回，这里收齐再清理，避免与清理竞态
		switch {
		case o.err == nil && winner == nil:
			w := o
			winner = &w
			cancelRace()
		case o.err != nil && firstErr == nil:
			firstErr = o.err
		}
	}
	if winner == nil {
		if firstErr != nil {
			return firstErr
		}
		return fmt.Errorf(`并行拉取 %s 失败`, p.image)
	}
	p.runner.Logf(`镜像站 %s 先完成，其余站点已取消`, winner.mirror)

	losers := make([]string, 0, len(started)-1)
	for _, mirror := range started {
		if strings.Compare(mirror, winner.mirror) != 0 {
			losers = append(losers, mirror)
		}
	}
	cleanupLosingRefs(p.ctx, p.cli, p.image, losers)
	return adoptPulledImage(&adoptPulledImageParams{
		ctx:      p.ctx,
		cli:      p.cli,
		image:    p.image,
		mirrored: winner.ref,
		runner:   p.runner,
	})
}

// pullViaMirrorSerial 串行兜底：按候选顺序逐个拉取，成功即停，失败换下一个。
// 并发友好（同一时刻只有一路下载），代价是首个站点慢/限流时会先等它。
func pullViaMirrorSerial(p *pullSitesParams) error {
	attempted := make([]string, 0, len(p.mirrors))
	var firstErr error
	for _, mirror := range p.mirrors {
		ref, ok := mirrorImageRef(mirror, p.image)
		if !ok {
			continue
		}
		p.runner.Logf(`经镜像站 %s 拉取：%s`, mirror, ref)
		err := pullImageWithProgress(p.ctx, p.cli, pullTarget{image: ref, registryAuth: registryAuthForRef(p.auth, ref)}, p.runner)
		if err == nil {
			cleanupLosingRefs(p.ctx, p.cli, p.image, attempted)
			return adoptPulledImage(&adoptPulledImageParams{
				ctx:      p.ctx,
				cli:      p.cli,
				image:    p.image,
				mirrored: ref,
				runner:   p.runner,
			})
		}
		if p.ctx.Err() != nil {
			return p.ctx.Err()
		}
		if firstErr == nil {
			firstErr = err
		}
		attempted = append(attempted, mirror)
		p.runner.Logf(`镜像站 %s 拉取失败（%v），尝试下一个站点`, mirror, err)
	}
	if firstErr != nil {
		return firstErr
	}
	return fmt.Errorf(`镜像 %s 无可用镜像站候选`, p.image)
}

// cleanupLosingRefs 清理落败站点可能已经落地的临时标签（mirrors 只传落败站点）。
// 镜像站是入口不是身份：任务结束前必须把 `<镜像站>/...` 引用清掉，失败只记
// 日志不报错。
func cleanupLosingRefs(ctx context.Context, cli *client.Client, image string, mirrors []string) {
	for _, mirror := range mirrors {
		ref, ok := mirrorImageRef(mirror, image)
		if !ok {
			continue
		}
		_, _ = cli.ImageRemove(ctx, ref, client.ImageRemoveOptions{Force: true})
	}
}

// prefixedProgress 给并行站点的进度加 `[站点]` 前缀；覆盖行 marker 也带上
// 站点，避免不同站点的同层进度互相覆盖。
type prefixedProgress struct {
	inner  pullProgress
	prefix string
}

func (p *prefixedProgress) Logf(format string, args ...any) {
	p.inner.Logf(`[%s] `+format, append([]any{p.prefix}, args...)...)
}

func (p *prefixedProgress) ReplaceLog(marker, format string, args ...any) {
	p.inner.ReplaceLog(p.prefix+`:`+marker, `[`+p.prefix+`] `+format, args...)
}

func (p *prefixedProgress) Command(command string) {
	p.inner.Command(`[` + p.prefix + `] ` + command)
}

// SetStepPercent 把并行站点的拉取进度转发给底层执行器；进度器自身保证单调
// 不回退，多站竞速时先推进的进度不会被后启动的站点拉低。
func (p *prefixedProgress) SetStepPercent(percent int) {
	if reporter, ok := p.inner.(stepPercentReporter); ok {
		reporter.SetStepPercent(percent)
	}
}
