// lxc_template_task.go 把 LXC 容器制作为本地模板镜像的后台任务。
//
// 模板制作需要停止容器、打包整个 rootfs，再恢复容器运行，耗时随磁盘大小
// 可达数分钟。HTTP 请求只负责创建任务并立即返回 task_id，前端弹窗轮询
// 任务日志；页面刷新或请求超时不会再打断制作过程。
package container

import (
	"context"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// lxcTemplateResourceKey 所有模板制作任务共用同一资源键：
// 同一时间只允许一个模板任务，避免两个容器同时停服打包或写入同名模板目录。
const lxcTemplateResourceKey = `lxc-container-template`

// LXCTemplateCreateTask 创建「制作 LXC 模板镜像」后台任务并返回任务 ID。
// 参数错误在任务外拦掉，用户立即看到原因；任务真正执行前还会再校验一次。
func (s *Service) LXCTemplateCreateTask(opt lxcapi.TemplateContainerOptions) (string, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return ``, err
	}
	name := strings.TrimSpace(opt.Name)
	templateName := strings.TrimSpace(opt.TemplateName)
	opt.Name = name
	opt.TemplateName = templateName
	if err := lxcapi.ValidateContainerTemplate(opt); err != nil {
		return ``, err
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeLXC,
		Operate:      taskdata.OperateLXCTemplateCreate,
		Name:         fmt.Sprintf(`制作 LXC 模板 [%s → %s]`, name, templateName),
		ResourceUuid: lxcTemplateResourceKey,
		// 模板任务中途取消会在步骤结束后恢复容器；不开放强制终止，
		// 避免打断 tar 后留下未清空的模板目录。
		ForceStop: false,
	}, tasksvc.Step{Name: `制作模板镜像`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
		return stepLXCTemplateCreate(r, opt)
	}})
}

// stepLXCTemplateCreate 执行模板制作并把过程输出接到任务日志。
func stepLXCTemplateCreate(r *tasksvc.Runner, opt lxcapi.TemplateContainerOptions) error {
	res, err := lxcapi.CreateContainerTemplateWithLog(opt, r.Logf)
	if err != nil {
		return err
	}
	state := `源容器未运行`
	if res.Restarted {
		state = `源容器已恢复运行`
	}
	r.SetResult(`模板 local/%s 已创建（%s，%s）`,
		strings.TrimSpace(opt.TemplateName), formatLXCSize(res.Image.Size), state)
	return nil
}

// formatLXCSize 把字节数转为任务摘要里的可读容量。
func formatLXCSize(size int64) string {
	switch {
	case size >= 1<<30:
		return fmt.Sprintf(`%.2f GiB`, float64(size)/(1<<30))
	case size >= 1<<20:
		return fmt.Sprintf(`%.1f MiB`, float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf(`%.1f KiB`, float64(size)/(1<<10))
	default:
		return fmt.Sprintf(`%d B`, size)
	}
}
