// lxc_create_task.go 把「从镜像创建 LXC 容器」做成后台任务。
//
// 创建链路包含镜像解包（远程可能触发下载）、loop 镜像格式化与挂载、
// 配置写入与启动确认，耗时随镜像大小可达分钟级。HTTP 请求只负责
// 创建任务并立即返回 task_id；创建的每一步（预检 / 网络 / rootfs /
// 配置 / DNS / 启动）实时写入任务日志，页面刷新或请求超时不再打断。
package container

import (
	"context"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// lxcCreateResourceKey 所有 LXC 创建任务共用同一资源键：同一时间只允许
// 一个创建任务，避免容器 ID 分配、lxc-create 解包与镜像缓存互相竞争。
const lxcCreateResourceKey = `lxc-container-create`

// LXCCreateTask 创建「从镜像创建 LXC 容器」后台任务并返回任务 ID。
// 参数错误在任务外拦掉，用户立即看到原因；任务真正执行前还会再预检一次。
func (s *Service) LXCCreateTask(opt lxcapi.CreateContainerOptions) (string, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return ``, err
	}
	name := strings.TrimSpace(opt.Name)
	hostname := strings.TrimSpace(opt.Hostname)
	if strings.Compare(hostname, ``) == 0 {
		hostname = name
	}
	opt.Name, opt.Hostname = name, hostname
	// 系统磁盘默认 10 GiB（0 归一化），负值在这里快速失败。
	if opt.RootfsSizeGB < 0 {
		return ``, fmt.Errorf(`系统磁盘大小不能为负数`)
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeLXC,
		Operate: taskdata.OperateLXCCreate,
		Name: fmt.Sprintf(`创建 LXC 容器 [%s · %s · %d GiB]`,
			name, opt.ImageID, effectiveRootfsSizeGB(opt.RootfsSizeGB)),
		ResourceUuid: lxcCreateResourceKey,
		// 创建失败会自动回滚（销毁半成品容器与磁盘目录），不开放强制终止，
		// 避免打断解包后留下无法清理的中间状态。
		ForceStop: false,
	}, tasksvc.Step{Name: `创建 LXC 容器`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		return stepLXCCreate(ctx, r, opt)
	}})
}

// stepLXCCreate 执行创建流程：lxcapi 的每一步（预检 / 网络 / rootfs /
// 配置 / DNS / 启动）都实时写入任务日志，终态写入任务结果摘要。
func stepLXCCreate(ctx context.Context, r *tasksvc.Runner, opt lxcapi.CreateContainerOptions) error {
	res, err := lxcapi.CreateContainerWithLog(ctx, opt, r.Logf)
	if err != nil {
		return err
	}
	// 启动失败时容器仍保留（CreateContainerResult.StartError 有说明），
	// 这里以告警文案收尾而不是把任务标成失败，便于用户按日志排查。
	if !res.Started && res.State == `stopped` && len(res.StartError) == 0 {
		r.SetResult(`容器 %s 已创建（未启动），系统磁盘 %d GiB`, res.Name, effectiveRootfsSizeGB(opt.RootfsSizeGB))
		return nil
	}
	if !res.Started {
		return fmt.Errorf(`容器 %s 已创建但启动失败：%s（容器已保留，详情见任务日志）`,
			res.Name, res.StartError)
	}
	detail := fmt.Sprintf(`容器 %s 已创建并运行（ID %d，系统磁盘 %d GiB`,
		res.Name, res.ContainerID, effectiveRootfsSizeGB(opt.RootfsSizeGB))
	if len(res.IPs) > 0 {
		detail += `，IP ` + strings.Join(res.IPs, `, `)
	}
	r.SetResult(`%s)`, detail)
	return nil
}

// effectiveRootfsSizeGB 返回展示用系统磁盘容量（0 → 默认 10 GiB）。
func effectiveRootfsSizeGB(v int) int {
	if v <= 0 {
		return 10
	}
	return v
}
