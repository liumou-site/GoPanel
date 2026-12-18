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
	"strings"
	"time"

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
//
// 克隆按阶段拆成多个步骤：准备（分配新 ID / 停源容器）、复制 rootfs（带
// 已复制字节进度）、复制附加磁盘、生成配置、恢复源容器、按需启动新容器。
// 每一步的开始 / 完成都会写入任务日志，current_step 与进度条随步骤推进。
func (s *Service) CloneLXCContainerTask(opt lxcapi.CloneContainerOptions) (string, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return ``, err
	}
	name := fmt.Sprintf(`克隆容器 [%s → %s]`, opt.Name, opt.NewName)
	var (
		sess     *lxcapi.CloneSession
		started  bool
		startErr string
	)
	finish := func(r *tasksvc.Runner) {
		res := sess.Result(started, startErr)
		r.SetResult(`已克隆为 %s（#%d，rootfs: %s）`, res.NewName, res.ContainerID, res.RootfsType)
	}
	steps := []tasksvc.Step{
		{Name: `校验并准备（分配新 ID、停止源容器）`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			session, err := lxcapi.PrepareClone(opt)
			if err != nil {
				return err
			}
			sess = session
			r.Logf(`源容器：%s（rootfs: %s），新容器：%s（#%d）`, sess.SourceName(), sess.RootfsType(), sess.NewName(), sess.ContainerID())
			if sess.SourceWasRunning() {
				r.Logf(`已停止运行中的源容器，克隆完成后自动恢复`)
			}
			return nil
		}},
		{Name: `复制 rootfs`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			if sess == nil {
				return fmt.Errorf(`克隆会话未初始化`)
			}
			total := sess.RootfsCopyTotal()
			r.Logf(`开始复制 %s rootfs，共 %s`, sess.RootfsType(), formatLXCSize(total))
			begin := time.Now()
			err := sess.CopyRootfs(func(done, all int64) {
				if all <= 0 {
					return
				}
				if done > all {
					done = all
				}
				pct := int(done * 100 / all)
				r.ReplaceLog(`lxc-clone-rootfs`, `复制 rootfs 进度：%s / %s（%d%%）`,
					formatLXCSize(done), formatLXCSize(all), pct)
				r.SetStepPercent(pct)
			})
			if err != nil {
				return sess.Abort(`复制 rootfs 失败`, err)
			}
			r.Logf(`rootfs 复制完成，耗时 %s`, time.Since(begin).Round(time.Second))
			return nil
		}},
		{Name: `复制附加磁盘`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			if sess == nil {
				return fmt.Errorf(`克隆会话未初始化`)
			}
			copied, err := sess.CopyDataDisks()
			if err != nil {
				return sess.Abort(`复制附加磁盘失败`, err)
			}
			if len(copied) == 0 {
				r.Logf(`源容器没有面板附加磁盘，无需复制`)
				return nil
			}
			r.Logf(`已复制 %d 个附加磁盘：%s`, len(copied), strings.Join(copied, `、`))
			return nil
		}},
		{Name: `生成克隆配置`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			if sess == nil {
				return fmt.Errorf(`克隆会话未初始化`)
			}
			warnings, err := sess.WriteConfig()
			if err != nil {
				return sess.Abort(`生成克隆配置失败`, err)
			}
			for _, w := range warnings {
				r.Logf(`警告：%s`, w)
			}
			r.Logf(`克隆配置与镜像元数据已写入`)
			return nil
		}},
		{Name: `恢复源容器运行`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			if sess == nil {
				return fmt.Errorf(`克隆会话未初始化`)
			}
			if !sess.SourceWasRunning() {
				r.Logf(`源容器原本未运行，无需恢复`)
			} else {
				warnings := sess.RestoreSource()
				for _, w := range warnings {
					r.Logf(`警告：%s`, w)
				}
				if len(warnings) == 0 {
					r.Logf(`源容器已恢复运行`)
				}
			}
			if !opt.Start {
				finish(r)
			}
			return nil
		}},
	}
	if opt.Start {
		steps = append(steps, tasksvc.Step{Name: `启动新容器`, Fn: func(_ context.Context, r *tasksvc.Runner) error {
			if sess == nil {
				return fmt.Errorf(`克隆会话未初始化`)
			}
			started, startErr = sess.StartNew()
			if startErr != `` {
				r.Logf(`警告：克隆完成但启动失败：%s`, startErr)
			} else if started {
				r.Logf(`新容器 %s 已启动`, sess.NewName())
			}
			finish(r)
			return nil
		}})
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeLXC,
		Operate:      taskdata.OperateLXCClone,
		Name:         name,
		ResourceUuid: lxcTaskResource(`lxc-clone`, opt.Name, opt.NewName),
		ForceStop:    false,
	}, steps...)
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
