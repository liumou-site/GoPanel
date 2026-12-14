// lxc_archive_task.go LXC 克隆与 rootfs 导出的后台任务化。
//
// 为什么任务化：两个操作都要停容器后搬移或压缩整个 rootfs，GB 级磁盘动辄
// 数分钟到数十分钟（底层 tar/cp 超时上限 6 小时），同步 HTTP 请求既没有稳定
// 进度，也会被前端与代理超时打断。改为后台任务后立即返回任务 ID，
// 过程日志实时可见；导出类任务把归档写进任务产物目录，任务中心凭票据下载
// （与镜像导出同一链路，产物默认保留 24 小时）。
//
// 模板制作同样任务化，但实现独立见 lxc_template_task.go（模板全局同时只允许
// 一个任务；克隆 / 导出按容器名防重入）。
//
// 注意：底层走宿主机 lxc-* / tar / cp 命令，不支持上下文取消——
// 因此不开放「强制终止」，取消只会在当前步骤结束时生效。
package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
)

// lxcTaskResource 生成防重入资源键；resource_uuid 列长度 36，使用摘要截断。
func lxcTaskResource(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s", prefix, parts)))
	return prefix + `-` + hex.EncodeToString(sum[:8])
}

// CloneLXCContainerTask 创建「克隆容器」后台任务，立即返回任务 ID。
func (s *Service) CloneLXCContainerTask(opt lxcapi.CloneContainerOptions) (string, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return ``, err
	}
	name := fmt.Sprintf(`克隆容器 [%s → %s]`, opt.Name, opt.NewName)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeLXC,
		Operate:      taskdata.OperateLXCClone,
		Name:         name,
		ResourceUuid: lxcTaskResource(`lxc-clone`, opt.Name, opt.NewName),
		ForceStop:    false,
	}, tasksvc.Step{Name: `复制 rootfs 与附加磁盘`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
		r.Logf(`源容器：%s，新容器名：%s（start=%v）`, opt.Name, opt.NewName, opt.Start)
		res, err := lxcapi.CloneContainer(opt)
		if err != nil {
			return err
		}
		for _, w := range res.Warnings {
			r.Logf(`警告：%s`, w)
		}
		if res.StartError != `` {
			r.Logf(`警告：克隆完成但启动失败：%s`, res.StartError)
		}
		r.SetResult(`已克隆为 %s（#%d，rootfs: %s）`, res.NewName, res.ContainerID, res.RootfsType)
		return nil
	}})
}

// ExportLXCContainerTask 创建「导出容器镜像」后台任务，立即返回任务 ID。
// 归档写进任务产物目录，任务成功后在任务中心（或进度弹窗）下载。
func (s *Service) ExportLXCContainerTask(name string) (string, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return ``, err
	}
	display := fmt.Sprintf(`导出容器镜像 [%s]`, name)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeLXC,
		Operate:      taskdata.OperateLXCExport,
		Name:         display,
		ResourceUuid: lxcTaskResource(`lxc-export`, name),
		ForceStop:    false,
	}, tasksvc.Step{Name: `停容器并打包 rootfs`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
		// 产物落任务产物目录，磁盘名 <任务ID>__<规范文件名>，下载时还原
		artifact, err := taskartifact.CreateFriendly(r.TaskID(), `lxc-rootfs.tar.gz`)
		if err != nil {
			return err
		}
		fileName, restarted, err := lxcapi.ExportContainerRootfsTo(name, artifact)
		if err != nil {
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		info, statErr := os.Stat(artifact)
		if statErr != nil {
			_ = taskartifact.RemovePath(artifact)
			return fmt.Errorf(`读取导出归档失败: %v`, statErr)
		}
		if err := taskartifact.FinalizePath(artifact); err != nil {
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		if restarted {
			r.Logf(`容器已恢复运行`)
		}
		r.SetArtifactPath(artifact)
		r.SetResult(`已导出容器 %s rootfs 为 %s（%s），保留 24 小时，可在任务中心下载`,
			name, fileName, formatLXCSize(info.Size()))
		return nil
	}})
}
