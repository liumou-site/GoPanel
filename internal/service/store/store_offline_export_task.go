// store_offline_export_task.go 已安装应用离线安装组合包导出的后台任务化。
//
// 为什么任务化：docker 应用要先 docker save 整个镜像再 gzip 重压缩，
// 大镜像打包动辄数分钟（docker save 超时放宽到 30 分钟），同步 HTTP 下载既
// 没有进度可看，也容易被前端 15 秒超时与代理缓冲打断。改为后台任务后立即
// 返回任务 ID，打包进度实时可见，产物落任务产物目录（保留 24 小时），
// 任务中心或进度弹窗凭票据下载。
package service

import (
	"context"
	"fmt"
	"io"
	"os"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
)

// InstalledExportPackageTask 创建「导出离线安装包」后台任务，立即返回任务 ID。
// 导出预览在创建任务前同步执行（只读元数据，秒级）：应用不可导出时直接报错，
// 不必等用户去任务中心看失败原因。
func (s *StoreService) InstalledExportPackageTask(id uint) (string, error) {
	preview, err := s.InstalledExportPreview(id)
	if err != nil {
		return ``, err
	}
	if len(preview.Problems) > 0 {
		return ``, fmt.Errorf(`该应用当前无法导出：%s`, joinExportProblems(preview.Problems))
	}
	display := fmt.Sprintf(`导出离线安装包 [%s]`, preview.Name)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateExportPackage,
		Name:         display,
		ResourceUuid: fmt.Sprintf(`store-export-%d`, id),
	}, tasksvc.Step{Name: `打包离线安装组合包`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`应用：%s %s（%s/%s）`, preview.Name, preview.Version, preview.Type, preview.Arch)
		if len(preview.Images) > 0 {
			r.Logf(`将打包镜像：%s`, joinExportImages(preview.Images))
		}
		pkg, err := s.InstalledExportPackage(id)
		if err != nil {
			return err
		}
		// 组合包生成为临时文件：搬进任务产物目录（优先 rename，跨设备回退复制）
		artifact, err := taskartifact.CreateFriendly(r.TaskID(), pkg.FileName)
		if err != nil {
			_ = os.Remove(pkg.Path)
			return err
		}
		if err := moveFile(pkg.Path, artifact); err != nil {
			_ = os.Remove(pkg.Path)
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		info, statErr := os.Stat(artifact)
		if statErr != nil {
			_ = taskartifact.RemovePath(artifact)
			return fmt.Errorf(`读取导出组合包失败: %v`, statErr)
		}
		if err := taskartifact.FinalizePath(artifact); err != nil {
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		r.SetArtifactPath(artifact)
		r.SetResult(`已导出离线安装包 %s（%s），保留 24 小时，可在任务中心下载`,
			pkg.FileName, exportHumanBytes(info.Size()))
		return nil
	}})
}

// joinExportImages 镜像清单的日志展示（逐行太长时截断）。
func joinExportImages(images []string) string {
	const maxShow = 5
	out := ``
	for i, img := range images {
		if i >= maxShow {
			out += fmt.Sprintf(` 等 %d 个`, len(images))
			return out
		}
		if i > 0 {
			out += `、`
		}
		out += img
	}
	return out
}

// moveFile 同目录/同设备 rename 搬移；跨设备时回退为复制 + 删源。
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src) // #nosec G304 -- src 由本包导出临时路径生成，非用户输入
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- dst 由 taskartifact.CreateFriendly 生成
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}

// exportHumanBytes 字节数的可读展示（导出任务结果用）。
func exportHumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), `KMGTPE`[exp])
}
