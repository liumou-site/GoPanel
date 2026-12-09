// image_pull_task.go 手动拉取镜像（按引用拉取）的后台任务。
//
// 与「镜像更新」不同：更新是对本地**已存在**的镜像按其标签重拉一遍，
// 而这里是从零拉取一个用户填写的引用（镜像管理页的「拉取」按钮）——
// 本地有没有都无所谓，拉完即可用。
//
// 拉取走 pullViaMirror，因而自动享有自定义镜像站加速：配置了镜像站时
// 实际请求 <镜像站>/library/nginx:1.27，落地后改回 nginx:1.27 并清掉临时标签。
package container

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// maxImageRefLen 镜像引用长度上限（防误粘一长串进任务名 / 日志）
const maxImageRefLen = 255

// imageRefInvalidChars 镜像引用不允许出现的字符：空白与 shell 里的分隔符 ——
// 合法引用只有 [a-z0-9] 加 . _ - : / @。
//
// 只拦「拼进来必然出事」的字符：这些字符进了任务名 / 日志会破坏排版，
// 也有可能被下游当作 shell 片段。合法性问题交给引擎回答（它比我们更清楚
// 什么样的引用格式能被接受），面板负责的是把引擎的原话和执行记录一起摆出来
// （见 stepPull 的失败文案，ISSUE #225）。
const imageRefInvalidChars = " \t\r\n\"'\\`$&|;<>()[]{}!^*"

// taskStepPullImageContext 手动拉取任务步骤间的共享数据。
type taskStepPullImageContext struct {
	svc      *Service
	image    string
	mirror   string // 本次拉取的镜像源覆盖（空=跟随系统设置 / none=直连 / URL）
	endpoint string // 目标引擎端点；留空时取默认引擎
}

// PullImageTask 创建「拉取镜像」后台任务并返回任务 ID（弹窗 / 任务中心轮询）。
// 同一引用已有运行中的拉取任务时防重入（ResourceUuid=标准化引用）。
//
// 入参先做纯校验：引用不能为空、不能超长、不能含非法字符 —— 这些在任务外
// 拦掉，用户改了立刻知道原因，不用等任务起跑再失败。
func (s *Service) PullImageTask(image, mirror string) (string, error) {
	return s.PullImageTaskAt(``, image, mirror)
}

// PullImageTaskAt 在指定引擎端点上创建拉取任务；端点留空时使用默认引擎。
func (s *Service) PullImageTaskAt(endpoint, image, mirror string) (string, error) {
	image, err := normalizePullImageRef(image)
	if err != nil {
		return ``, err
	}
	mirror, err = normalizePullMirror(mirror)
	if err != nil {
		return ``, err
	}
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return ``, err
	}
	tc := &taskStepPullImageContext{svc: s, image: image, mirror: mirror, endpoint: target.Endpoint}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImagePull,
		Name:         fmt.Sprintf(`拉取镜像 [%s]`, image),
		ResourceUuid: target.Endpoint + `#` + image, // 同引用不同引擎互不阻塞
	}, tasksvc.Step{Name: `拉取镜像`, Fn: tc.stepPull})
}

// normalizePullImageRef 校验收敛镜像引用：去空白、查长度与非法字符。
// 不做更重的解析（如拆分主机 / 命名空间）—— 那交给拉取阶段的
// mirrorImageRef，这里只把「显然不合法」的输入挡在任务之外。
func normalizePullImageRef(raw string) (string, error) {
	image := strings.TrimSpace(raw)
	if strings.Compare(image, ``) == 0 {
		return ``, errors.New(`镜像引用不能为空，例如 nginx:latest 或 alpine:3.20`)
	}
	if len(image) > maxImageRefLen {
		return ``, fmt.Errorf(`镜像引用过长（最多 %d 字符）`, maxImageRefLen)
	}
	// 带协议的引用（https://host/nginx:1.27）是复制粘贴最常见的一种手误，
	// 拼进引擎只会得到 invalid reference format。这里直接点明「引用里不能带协议」
	if strings.Contains(image, `://`) {
		return ``, fmt.Errorf(`镜像引用不能带协议头，请只填 仓库地址/镜像名:标签（如 alpine:3.20）：%s`, raw)
	}
	if strings.ContainsAny(image, imageRefInvalidChars) {
		return ``, fmt.Errorf(`镜像引用含非法字符：%s`, raw)
	}
	return image, nil
}

// normalizePullMirror 校验拉取时选择的镜像源：空（跟随系统设置）与 none
// （直连）放行；其余两种形态都合法——完整 http(s) URL（外部接口 / daemon
// registry-mirrors 的存储形态）或裸 主机[:端口]（面板镜像站的存储形态，
// 镜像引用拼接本就不带协议）。别名拉取把它拼进镜像引用前在这里拦掉非法
// 值，而不是等 docker 报「invalid reference format」。
func normalizePullMirror(raw string) (string, error) {
	mirror := strings.TrimSpace(raw)
	if strings.Compare(mirror, ``) == 0 || strings.Compare(mirror, `none`) == 0 {
		return mirror, nil
	}
	if u, err := url.Parse(mirror); err == nil && (strings.Compare(u.Scheme, `http`) == 0 || strings.Compare(u.Scheme, `https`) == 0) {
		if strings.Compare(u.Host, ``) == 0 {
			return ``, fmt.Errorf(`镜像源地址非法（应为 https://host[:port] 或 host[:port]）：%s`, raw)
		}
		return strings.TrimRight(mirror, `/`), nil
	}
	// 裸主机形态：去尾斜杠后须像主机名（含点或带端口），不含空白与路径分隔符
	host := strings.TrimRight(mirror, `/`)
	if strings.Compare(host, ``) == 0 || strings.ContainsAny(host, " 	") || strings.Contains(host, `/`) ||
		(!strings.Contains(host, `.`) && !strings.Contains(host, `:`)) {
		return ``, fmt.Errorf(`镜像源地址非法（应为 https://host[:port] 或 host[:port]）：%s`, raw)
	}
	return host, nil
}

// stepPull 拉取镜像（逐层实时进度）。经镜像站拉取时的拼接与临时标签清理
// 全在 pullViaMirror 内完成；本地已有该引用时 docker pull 自带增量。
func (tc *taskStepPullImageContext) stepPull(ctx context.Context, r *tasksvc.Runner) error {
	target, err := resolveEngineTarget(tc.endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if err := tc.svc.pullViaMirrorP(pullViaMirrorParams{
		ctx: ctx, cli: cli, image: tc.image, runner: r, mirror: tc.mirror,
		endpoint: target.Endpoint,
	}); err != nil {
		// 拉取失败但本地已有该镜像：沿用本地镜像（与更新 / 编排口径一致）。
		// 结论只陈述「本次拉取没成功、继续用本地这份」这个可核实的事实，
		// 引擎原文已由 pullImageWithProgress 原样写进日志，不再改写/归纳。
		if exists, existErr := imageExists(ctx, cli, tc.image); existErr == nil && exists {
			r.Logf(`⚠ 拉取未成功（原始错误见上方），沿用本地已有镜像 %s 继续`, tc.image)
			r.SetResult(`拉取 %s 未成功，已沿用本地已有镜像`, tc.image)
			return nil
		}
		// 用户文案、引擎原文、执行记录三者一起给：前者回答「怎么办」，中间那句
		// 回答「到底怎么了」，最后那句给出「拿什么跑出来的」—— 没有最后一句，
		// 用户只能对着 invalid reference format 干瞪眼（见 ISSUE #225）
		if cmds := r.Commands(); len(cmds) > 0 {
			return berrors.Wrap(berrors.CodeDockerImageNotFound,
				fmt.Sprintf(`拉取镜像 %s 失败，引擎原始响应：%v（本次执行：%s）`,
					tc.image, err, strings.Join(cmds, `；`)), err)
		}
		return berrors.Wrap(berrors.CodeDockerImageNotFound,
			fmt.Sprintf(`拉取镜像 %s 失败，引擎原始响应：%v`, tc.image, err), err)
	}
	// 引擎自己会输出 Pulled / Image is up to date，这里只说明「拉取动作结束」，
	// 不对「是否最新 / 是否更新」下判断
	r.SetResult(`拉取请求已结束：%s`, tc.image)
	Svc.InvalidateInfo()
	return nil
}
