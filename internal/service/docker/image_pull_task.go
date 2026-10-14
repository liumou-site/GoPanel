// image_pull_task.go 手动拉取镜像（按引用拉取）的后台任务。
//
// 与「镜像更新」不同：更新是对本地**已存在**的镜像按其标签重拉一遍，
// 而这里是从零拉取一个用户填写的引用（镜像管理页的「拉取」按钮）——
// 本地有没有都无所谓，拉完即可用。
//
// 拉取走 pullViaMirror，因而自动享有自定义镜像站加速：配置了镜像站时
// 实际请求 <镜像站>/library/nginx:1.27，落地后改回 nginx:1.27 并清掉临时标签。
package docker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
)

// maxImageRefLen 镜像引用长度上限（防误粘一长串进任务名 / 日志）
const maxImageRefLen = 255

// imageRefInvalidChars 镜像引用不允许出现的字符：空白与 shell / URL 里的
// 分隔符 —— 合法镜像名只有 [a-z0-9] 加 . _ - : / @。
const imageRefInvalidChars = " \t\r\n\"'\\`$&|;<>()[]{}?!#%^*=+,"

// startPullImageParams 手动拉取镜像任务的入参。
type startPullImageParams struct {
	svc   *Service // 业务服务（拉取阶段复用其客户端）
	image string   // 归一化后的镜像引用
}

// taskStepPullImageContext 手动拉取任务步骤间的共享数据。
type taskStepPullImageContext struct {
	svc   *Service
	image string
}

// PullImageTask 创建「拉取镜像」后台任务并返回任务 ID（弹窗 / 任务中心轮询）。
// 同一引用已有运行中的拉取任务时防重入（ResourceUuid=标准化引用）。
//
// 入参先做纯校验：引用不能为空、不能超长、不能含非法字符 —— 这些在任务外
// 拦掉，用户改了立刻知道原因，不用等任务起跑再失败。
func (s *Service) PullImageTask(image string) (string, error) {
	image, err := normalizePullImageRef(image)
	if err != nil {
		return ``, err
	}
	tc := &taskStepPullImageContext{svc: s, image: image}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImagePull,
		Name:         fmt.Sprintf(`拉取镜像 [%s]`, image),
		ResourceUuid: image, // 同一引用防重复拉起
	}, tasksvc.Step{Name: `拉取镜像`, Fn: tc.stepPull})
}

// normalizePullImageRef 校验收敛镜像引用：去空白、查长度与非法字符。
// 不做更重的解析（如拆分主机 / 命名空间）—— 那交给拉取阶段的
// mirrorImageRef，这里只把「显然不合法」的输入挡在任务之外。
func normalizePullImageRef(raw string) (string, error) {
	image := strings.TrimSpace(raw)
	if image == `` {
		return ``, errors.New(`镜像引用不能为空，例如 nginx:latest 或 alpine:3.20`)
	}
	if len(image) > maxImageRefLen {
		return ``, fmt.Errorf(`镜像引用过长（最多 %d 字符）`, maxImageRefLen)
	}
	if strings.ContainsAny(image, imageRefInvalidChars) {
		return ``, fmt.Errorf(`镜像引用含非法字符：%s`, raw)
	}
	return image, nil
}

// stepPull 拉取镜像（逐层实时进度）。经镜像站拉取时的拼接与临时标签清理
// 全在 pullViaMirror 内完成；本地已有该引用时 docker pull 自带增量。
func (tc *taskStepPullImageContext) stepPull(ctx context.Context, r *tasksvc.Runner) error {
	cli, err := tc.svc.Client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if err := pullViaMirror(ctx, cli, tc.image, r); err != nil {
		// 拉取失败但本地已有该镜像：沿用本地镜像（与更新 / 编排口径一致），
		// 只是提示「用的是本地已有的那份」，不算失败。
		if exists, existErr := imageExists(ctx, cli, tc.image); existErr == nil && exists {
			r.Logf(`⚠ 拉取失败（%v），使用本地已有镜像 %s`, err, tc.image)
			r.SetResult(`镜像 %s 已存在（使用本地镜像）`, tc.image)
			return nil
		}
		return berrors.Wrap(berrors.CodeDockerImageNotFound,
			fmt.Sprintf(`拉取镜像 %s 失败，请检查镜像名是否正确、网络与镜像加速是否可用`, tc.image), err)
	}
	r.SetResult(`镜像 %s 拉取完成`, tc.image)
	return nil
}
