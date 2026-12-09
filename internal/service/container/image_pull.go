// image_pull.go 镜像拉取的统一入口：自定义镜像站拼接、拉取后改回正式引用。
// （镜像引用的解析与镜像站改写规则见 image_ref.go）
//
// 背景：daemon.json 的 registry-mirrors 只能整台机器共用一份，且只对
// Docker Hub 生效 —— 遇到私有仓库（harbor.example.com/app/api）时，加速站
// 往往不代理，直连又太慢。这里给「面板发起的每一次拉取」单独加一层镜像站：
//
//	nginx:1.27  +  docker.1ms.run  →  docker.1ms.run/library/nginx:1.27
//
// 拉完就地 `docker tag` 改回 `nginx:1.27`，并删掉那条带镜像站的临时 tag ——
// 否则本地会同时留下两个引用，列表里凭空多出一堆 `docker.1ms.run/...`。
//
// 三条贯穿始终的规则：
//   - 镜像站是「加速入口」不是「身份」：带镜像站的 tag 只在拉取过程中存在，
//     任务结束前一定清掉（含失败路径）；
//   - 本地已有同名镜像 = 已经是正式引用，跳过拼接（`docker pull` 自带增量）；
//   - 镜像站没配 / 不适用（非 Docker Hub 镜像）时行为与从前完全一致。
package container

import (
	"context"
	"fmt"
	"strings"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// 拉取镜像源覆盖取值：
//
//	空串  = 跟随系统设置（面板镜像站，KV image_mirror，历史行为）
//	none  = 本次直连（显式不用任何加速）
//	URL   = 本次强制经该镜像站拉取（拉取按钮上选择的源）
const mirrorOverrideDirect = `none`

// pullViaMirror 按自定义镜像站拉取镜像；未配置镜像站（或该镜像不走 Hub）时
// 退化为直连拉取。
//
// **先看本地是否已有正式引用**，有直连 `docker pull` 即可：本地已存在的镜像
// 不可能「已是最新」——它缺的正是这次想要的新版本。
//
// 走镜像站时必须分两步（无法一次到位）：
//
//  1. `docker pull <镜像站>/library/nginx:1.27` —— 镜像站按自己的路由取回镜像，
//     落到本地的镜像 RepoTags 是这条带镜像站的引用；
//  2. `docker tag` 改回 `nginx:1.27`，再删除带镜像站的引用。
//
// 直接 `docker pull --platform` 之类的「一步到位」企图都不成立：pull 的引用
// 就是落地的引用，Docker 没有「从 A 拉、按 B 命名」的原语。
func (s *Service) pullViaMirror(ctx context.Context, cli *client.Client, image string, r *tasksvc.Runner) error {
	return s.pullViaMirrorP(pullViaMirrorParams{ctx: ctx, cli: cli, image: image, runner: r})
}

// pullViaMirrorParams 一次拉取的入参（镜像源覆盖见 mirrorOverrideDirect
// 上方的取值说明）。
type pullViaMirrorParams struct {
	ctx      context.Context
	cli      *client.Client
	image    string
	runner   *tasksvc.Runner
	mirror   string            // 本次拉取的镜像源覆盖：空=跟随系统设置 / none=直连 / URL
	endpoint string            // 目标引擎端点；留空时取 cli 实际连接的端点
	auth     *registryAuthInfo // 匹配到的仓库凭据；由 pullViaMirrorP 解析，调用方可留空
}

// pullViaMirrorP 同 pullViaMirror，但允许本次拉取覆盖镜像源：拉取按钮的
// 「选择镜像地址」走这里；容器创建 / 编排拉取不受影响（不传覆盖，
// 仍跟随系统设置）。
//
// 跟随系统设置时按面板加速镜像池拉取（见 image_pull_race.go）：
// 池内多站点并行竞速或串行兜底，先成功的站点胜出。用户显式选站（拉取弹窗
// 指定了地址）仍然只走该站点，尊重明确选择。
func (s *Service) pullViaMirrorP(p pullViaMirrorParams) (retErr error) {
	requested := strings.TrimSpace(p.mirror)
	// 凭据必须按真正执行拉取的引擎匹配：绑定引擎的仓库只对绑定端点生效，
	// 未绑定的只对默认引擎生效。cli.DaemonHost 是本次拉取的权威端点。
	if strings.Compare(strings.TrimSpace(p.endpoint), ``) == 0 {
		p.endpoint = strings.TrimSpace(p.cli.DaemonHost())
	}
	// 先按镜像 host 找面板托管的仓库凭据，并在真正拉取前调用 daemon
	// /auth 做一次登录校验；Docker daemon 不持久化 /auth 结果，随后
	// ImagePull 仍要带同一份 X-Registry-Auth（见 registry_auth.go）。
	if p.auth == nil {
		auth, err := s.registryAuthForImageAt(p.endpoint, p.image)
		if err != nil {
			return err
		}
		p.auth = auth
	}
	if p.auth != nil {
		defer func() {
			// 拉取阶段如果确认是认证失败，直接把仓库条目标成 fail：
			// 这样“检测通过但拉取 unauthorized”不会再长期不一致。
			s.recordRegistryPullAuthResult(p.auth, retErr)
		}()
		if err := loginRegistryAuth(p.ctx, p.cli, p.auth); err != nil {
			return err
		}
		p.runner.Logf(`已使用镜像仓库 %s 的凭据登录（用户 %s）`, p.auth.server, p.auth.username)
	} else if host, ok := registryHostForImage(p.image); ok && !isDockerHubHost(host) {
		p.runner.Logf(`未找到镜像仓库 %s 的有效凭据，按匿名方式拉取；私有镜像请先在「镜像仓库」添加凭据`, host)
	}
	explicit := strings.Compare(requested, ``) != 0 && strings.Compare(requested, mirrorOverrideDirect) != 0
	if strings.Compare(requested, mirrorOverrideDirect) == 0 {
		return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
	}
	exists, err := imageExists(p.ctx, p.cli, p.image)
	if err != nil {
		return err
	}
	if exists {
		return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
	}
	mirror := requested
	if !explicit {
		if !isDockerHubImage(p.image) {
			p.runner.Logf(`镜像 %s 非 Docker Hub 仓库，镜像站不适用，改直连拉取`, p.image)
			return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
		}
		candidates := PanelPullMirrors()
		if len(candidates) > 1 {
			params := &pullSitesParams{
				ctx: p.ctx, cli: p.cli, image: p.image, mirrors: candidates, runner: p.runner,
				auth: p.auth,
			}
			// 默认并行竞速；用户可在镜像加速卡片切换为串行兜底
			if strings.Compare(containersvc.PullStrategyGet().Strategy, containersvc.PullStrategySerial) == 0 {
				return pullViaMirrorSerial(params)
			}
			return pullViaMirrorRace(params)
		}
		if len(candidates) == 0 {
			return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
		}
		mirror = candidates[0]
	}
	if strings.Compare(mirror, ``) == 0 {
		return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
	}
	mirrored, ok := mirrorImageRef(mirror, p.image)
	if !ok {
		p.runner.Logf(`镜像 %s 非 Docker Hub 仓库，镜像站 %s 不适用，改直连拉取`, p.image, mirror)
		return pullImageWithProgress(p.ctx, p.cli, pullTarget{image: p.image, registryAuth: registryAuthForRef(p.auth, p.image)}, p.runner)
	}
	p.runner.Logf(`经镜像站 %s 拉取：%s`, mirror, mirrored)
	if err := pullImageWithProgress(p.ctx, p.cli, pullTarget{image: mirrored, registryAuth: registryAuthForRef(p.auth, mirrored)}, p.runner); err != nil {
		return err
	}
	return adoptPulledImage(&adoptPulledImageParams{
		ctx:      p.ctx,
		cli:      p.cli,
		image:    p.image,
		mirrored: mirrored,
		runner:   p.runner,
	})
}

// adoptPulledImageParams 一次「改回正式引用」所需的全部对象。
//
// 聚成结构体是因为 gvt 门禁限制单函数最多 4 个参数，而这一步天然要
// 「引擎客户端 + 两个引用（正式 / 镜像站）+ 任务日志」四件套，散成位置
// 参数即超限；且 image 与 mirrored 同为字符串，位置调用极易接反。
type adoptPulledImageParams struct {
	ctx      context.Context // 拉取上下文
	cli      *client.Client  // 引擎客户端
	image    string          // 正式引用（要改回到的那个）
	mirrored string          // 带镜像站的临时引用（拉取时落地的那个）
	runner   *tasksvc.Runner // 任务日志（记录 tag / 清理结果）
}

// adoptPulledImage 把镜像站引用落地为正式引用：先打正式 tag，再删镜像站 tag。
//
// 顺序不能反：先删镜像站 tag 会让镜像失去全部标签（悬空），此时再按
// 镜像站引用打 tag 就找不到目标了。删除失败只记日志不报错 —— 拉取本身
// 已经成功，多一个别名值得提示，但不该让整次拉取判定为失败。
func adoptPulledImage(p *adoptPulledImageParams) error {
	// 改写标签也记进任务记录：镜像站引用与正式引用的对应关系就藏在这一步
	p.runner.Command(`POST /images/` + p.image + `/tag?repo=` + p.mirrored + `（改回正式标签）`)
	if _, err := p.cli.ImageTag(p.ctx, client.ImageTagOptions{Source: p.mirrored, Target: p.image}); err != nil {
		return fmt.Errorf(`镜像已拉取，但改回正式标签 %s 失败: %v`, p.image, err)
	}
	p.runner.Logf(`已改回正式标签：%s → %s`, p.mirrored, p.image)
	p.runner.Command(`DELETE /images/` + p.mirrored + `?force=1（清理镜像站临时标签）`)
	if _, err := p.cli.ImageRemove(p.ctx, p.mirrored, client.ImageRemoveOptions{Force: true}); err != nil {
		p.runner.Logf(`⚠ 清理临时标签 %s 失败：%v`, p.mirrored, err)
		return nil
	}
	p.runner.Logf(`已清理临时标签：%s`, p.mirrored)
	return nil
}

// PullForTask 拉取单个镜像并把逐层进度写入任务日志（供其它业务域复用：
// 商店安装的预拉取等）。拉取失败但本地已有同一引用时沿用本地镜像继续，
// 与安装语义一致；**更新路径必须使用 PullForTaskStrict**，不能拿旧镜像
// 冒充本次拉取结果去替换 / 重启容器。
func (s *Service) PullForTask(ctx context.Context, image string, r *tasksvc.Runner) error {
	return s.pullForTask(ctx, image, r, true)
}

// PullForTaskStrict 与 PullForTask 相同，但拉取失败一律返回错误，不允许
// 回退到本地旧镜像。Docker 应用更新必须先确保目标镜像拉取成功，再重建容器。
func (s *Service) PullForTaskStrict(ctx context.Context, image string, r *tasksvc.Runner) error {
	return s.pullForTask(ctx, image, r, false)
}

// pullForTask 拉取实现；allowLocalFallback 仅安装路径为 true。
func (s *Service) pullForTask(ctx context.Context, image string, r *tasksvc.Runner, allowLocalFallback bool) error {
	cli, err := s.Client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if err := s.pullViaMirror(ctx, cli, image, r); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if allowLocalFallback {
			// 拉取失败但本地已有该镜像：沿用本地镜像继续
			if exists, existErr := imageExists(ctx, cli, image); existErr == nil && exists {
				r.Logf(`⚠ 拉取失败（%v），使用本地已有镜像继续`, err)
				return nil
			}
		}
		return err
	}
	return nil
}
