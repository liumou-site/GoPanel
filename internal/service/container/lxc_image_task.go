// lxc_image_task.go 拉取 LXC 模板镜像的后台任务。
//
// 与 Docker 镜像拉取（image_pull_task.go）同范式：HTTP 只负责创建任务并
// 立即返回 task_id，下载过程的日志（索引解析、下载进度、解包、写缓存）经
// 任务中心实时输出，前端弹窗轮询展示。同一 dist/release/arch/variant 防重入。
package container

import (
	"context"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// LXCPullImageTask 创建「拉取 LXC 镜像」后台任务并返回任务 ID。
// 镜像站留空时跟随系统设置；参数非法在任务外拦掉，用户立刻知道原因。
func (s *Service) LXCPullImageTask(opt lxcapi.PullImageOptions) (string, error) {
	if strings.Compare(strings.TrimSpace(opt.Mirror), ``) == 0 {
		opt.Mirror = containersettings.LXCMirrorGet().Mirror
	}
	opt, err := lxcapi.NormalizePullImageOptions(opt)
	if err != nil {
		return ``, err
	}
	key := strings.Join([]string{opt.Dist, opt.Release, opt.Arch, opt.Variant}, `/`)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeLXC,
		Operate:      taskdata.OperateLXCImagePull,
		Name:         fmt.Sprintf(`拉取 LXC 镜像 [%s]`, key),
		ResourceUuid: key, // 同一镜像防重复拉起
		ForceStop:    true,
	}, tasksvc.Step{Name: `拉取镜像`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		return stepLXCPullImage(ctx, r, opt)
	}})
}

// stepLXCPullImage 执行拉取并把过程输出接到任务日志。
func stepLXCPullImage(ctx context.Context, r *tasksvc.Runner, opt lxcapi.PullImageOptions) error {
	opt.Logf = r.Logf
	opt.OnProgress = r.SetStepPercent
	entry, err := lxcapi.PullImage(ctx, opt)
	if err != nil {
		return err
	}
	r.SetResult(`LXC 镜像已缓存：%s`, entry.ID)
	return nil
}
