// image_pull.go 镜像拉取的统一入口：自定义镜像站拼接、拉取后改回正式引用。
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
package docker

import (
	"context"
	"fmt"
	"strings"

	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// dockerHubHost Docker Hub 的官方主机名（显式写出来时按 Hub 处理）
const dockerHubHost = `docker.io`

// dockerHubLibraryNamespace Hub 官方镜像的隐含命名空间（library/nginx）
const dockerHubLibraryNamespace = `library`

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
func pullViaMirror(ctx context.Context, cli *client.Client, image string, r *tasksvc.Runner) error {
	return pullViaMirrorP(pullViaMirrorParams{ctx: ctx, cli: cli, image: image, runner: r})
}

// pullViaMirrorParams 一次拉取的入参（镜像源覆盖见 mirrorOverrideDirect
// 上方的取值说明）。
type pullViaMirrorParams struct {
	ctx    context.Context
	cli    *client.Client
	image  string
	runner *tasksvc.Runner
	mirror string // 本次拉取的镜像源覆盖：空=跟随系统设置 / none=直连 / URL
}

// pullViaMirrorP 同 pullViaMirror，但允许本次拉取覆盖镜像源：拉取按钮的
// 「选择镜像地址」走这里；容器创建 / 编排拉取不受影响（不传覆盖，
// 仍跟随系统设置）。
func pullViaMirrorP(p pullViaMirrorParams) error {
	mirror := strings.TrimSpace(p.mirror)
	if mirror == `` {
		mirror = dockersvc.ImageMirrorGet().Mirror
	}
	if mirror == `` || mirror == mirrorOverrideDirect {
		return pullImageWithProgress(p.ctx, p.cli, p.image, p.runner)
	}
	exists, err := imageExists(p.ctx, p.cli, p.image)
	if err != nil {
		return err
	}
	if exists {
		return pullImageWithProgress(p.ctx, p.cli, p.image, p.runner)
	}
	mirrored, ok := mirrorImageRef(mirror, p.image)
	if !ok {
		p.runner.Logf(`镜像 %s 非 Docker Hub 仓库，镜像站 %s 不适用，改直连拉取`, p.image, mirror)
		return pullImageWithProgress(p.ctx, p.cli, p.image, p.runner)
	}
	p.runner.Logf(`经镜像站 %s 拉取：%s`, mirror, mirrored)
	if err := pullImageWithProgress(p.ctx, p.cli, mirrored, p.runner); err != nil {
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

// imageRef 拆解后的镜像引用。
type imageRef struct {
	host      string // 仓库主机（空 = Docker Hub 的省略写法）
	path      string // 命名空间与仓库名（`library/nginx`）
	tagDigest string // 标签或摘要的原文（含 `:` / `@` 前缀，空表示缺省 latest）
}

// mirrorImageRef 把镜像引用改写成「经镜像站」的形式；该镜像不走 Docker Hub
// （或引用本身已带镜像站）时返回 false。
//
// 规则与 `docker pull` 对 Hub 的省略写法一致：
//   - `nginx`            → `<镜像站>/library/nginx`（缺省 tag 交给 pull 补 latest）
//   - `nginx:1.27`       → `<镜像站>/library/nginx:1.27`
//   - `library/nginx`    → `<镜像站>/library/nginx`
//   - `nginx@sha256:...` → `<镜像站>/library/nginx@sha256:...`
//   - `docker.io/nginx`  → `<镜像站>/library/nginx`（显式主机名换成镜像站）
//   - `harbor.example.com/app/api` → 不适用（镜像站不为其代理）
func mirrorImageRef(mirror, image string) (string, bool) {
	image = strings.TrimSpace(image)
	mirror = strings.TrimSpace(mirror)
	if image == `` || mirror == `` {
		return ``, false
	}
	// 镜像站以完整 URL 形态存储（https://docker.1panel.live）时，协议头不能
	// 拼进镜像引用 —— `https://host/library/alpine:3.20` 不是合法引用，引擎只会
	// 回一句 invalid reference format。引用里只保留 host[:port]。
	mirror = mirrorRefHost(mirror)
	if mirror == `` {
		return ``, false
	}
	ref, ok := parseImageRef(image)
	if !ok {
		return ``, false
	}
	if ref.host != `` && !isDockerHubHost(ref.host) {
		// 私有仓库 / 其它公共仓库：镜像站不为其代理，直连
		return ``, false
	}
	if !hasNamespace(ref.path) {
		ref.path = dockerHubLibraryNamespace + `/` + ref.path
	}
	return mirror + `/` + ref.path + ref.tagDigest, true
}

// mirrorRefHost 把镜像站地址压成镜像引用里的主机段：
// `https://docker.1panel.live/` → `docker.1panel.live`，裸主机原样返回。
// 全是斜杠等异常形态时返回空串（调用方按「不拼接」处理，宁可直连也不拼出
// 一条引擎看不懂的引用）。
func mirrorRefHost(mirror string) string {
	host := strings.TrimSpace(mirror)
	if idx := strings.Index(host, `://`); idx >= 0 {
		host = host[idx+3:]
	}
	host = strings.TrimRight(host, `/`)
	if cut := strings.IndexAny(host, `/?`); cut >= 0 {
		host = host[:cut]
	}
	if cut := strings.Index(host, `@`); cut >= 0 { // 去掉可能存在的 user[:pass]@
		host = host[cut+1:]
	}
	if host == `` || strings.ContainsAny(host, " \t") || strings.Contains(host, `/`) {
		return ``
	}
	return host
}

// parseImageRef 把镜像引用拆成「主机 / 路径 / 标签或摘要」。
//
// 判定依据是 Docker 的「第一个路径段是否含 . 或 :（或就是 localhost）」规则：
// `registry:5000/a/b` 的第一段是主机，而 `library/nginx` 的第一段只是命名空间。
// 摘要与标签都不参与路径分隔判断 —— `a/b@sha256:...` 里的冒号属于摘要，
// 不写摘要时 `a/b:1.0` 的冒号属于标签，两者都得先切出去再看路径。
func parseImageRef(image string) (imageRef, bool) {
	head, tagDigest := splitImageTagDigest(image)
	segments := strings.Split(head, `/`)
	for _, seg := range segments {
		if seg == `` {
			return imageRef{}, false
		}
	}
	first := segments[0]
	if len(segments) == 1 || !isImageHostSegment(first) {
		return imageRef{path: head, tagDigest: tagDigest}, true
	}
	return imageRef{host: first, path: strings.Join(segments[1:], `/`), tagDigest: tagDigest}, true
}

// splitImageTagDigest 切出标签 / 摘要原文（含前缀符号），并从引用中移除。
func splitImageTagDigest(image string) (head, tagDigest string) {
	if idx := strings.LastIndex(image, `@`); idx > 0 {
		return image[:idx], image[idx:]
	}
	// 冒号只在最后一个路径段里才算标签：`registry:5000/nginx` 的冒号是主机端口
	slash := strings.LastIndex(image, `/`)
	if idx := strings.LastIndex(image, `:`); idx > slash+1 {
		return image[:idx], image[idx:]
	}
	return image, ``
}

// isImageHostSegment 首个路径段是否为主机名（Docker 的判定规则：含 . 或 :，
// 或为大写保留的 localhost）。
func isImageHostSegment(seg string) bool {
	if strings.EqualFold(seg, `localhost`) {
		return true
	}
	return strings.ContainsAny(seg, `.:`)
}

// isDockerHubHost 是否 Docker Hub 的官方主机名（含带端口 / 旧域名的写法）。
func isDockerHubHost(host string) bool {
	if idx := strings.Index(host, `:`); idx >= 0 {
		host = host[:idx]
	}
	switch strings.ToLower(host) {
	case dockerHubHost, `index.docker.io`, `registry-1.docker.io`, `registry.docker.io`:
		return true
	default:
		return false
	}
}

// hasNamespace 引用是否已带命名空间（`library/nginx` 中的 library）。
func hasNamespace(rest string) bool {
	return strings.Contains(rest, `/`)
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
	if err := pullViaMirror(ctx, cli, image, r); err != nil {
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
