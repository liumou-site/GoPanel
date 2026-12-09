// image_export_task.go 镜像导出为 tar 归档的后台任务化。
//
// 为什么不直接流式返回：docker save 大镜像要读完整镜像层再打包，动辄几百 MB
// 到数 GB，HTTP 请求既无法给出稳定进度，也容易被前端超时或代理缓冲打断。
// 这里改为后台任务把归档写到磁盘，任务成功后凭任务 ID 在任务中心流式下载，
// 文件默认保留 24 小时（保存目录与时长见 service/imageexport）。
package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/imageexport"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// imageExportTimeout 镜像导出超时（大镜像打包同样可能耗时数分钟）。
const imageExportTimeout = 30 * time.Minute

// ExportImageTask 创建镜像导出后台任务，立即返回任务 ID。
// image 为镜像引用（优先标签），endpoint 为聚合列表里的目标引擎；
// 同一引擎同一引用已有导出任务时返回 tasksvc.ErrTaskRunning。
func (s *Service) ExportImageTask(image, endpoint string) (string, error) {
	ref := strings.TrimSpace(image)
	if strings.Compare(ref, ``) == 0 {
		return ``, fmt.Errorf(`镜像引用不能为空`)
	}
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return ``, err
	}
	name := fmt.Sprintf(`导出镜像 [%s]`, ref)
	if len([]rune(name)) > 120 {
		name = string([]rune(name)[:117]) + `...`
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateExport,
		Name:         name,
		ResourceUuid: imageExportResource(target.Endpoint, ref),
		ForceStop:    true, // 中途终止只会留下半个归档，任务会自行删除
	}, tasksvc.Step{Name: `导出镜像归档`, Fn: s.taskStepExportImage(ref, target)})
}

// imageExportResource 生成防重入资源键；resource_uuid 列长度 36，使用摘要截断。
func imageExportResource(endpoint, image string) string {
	sum := sha256.Sum256([]byte(endpoint + "\x00" + image))
	return `img-export-` + hex.EncodeToString(sum[:8])
}

// taskStepExportImage 调 Docker ImageSave，把 tar 流写入任务专属文件并设为只读。
func (s *Service) taskStepExportImage(ref string, target EngineTarget) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`目标引擎：%s（%s）`, target.Label(), target.Endpoint)
		cli, err := target.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()

		saveCtx, cancel := withTimeout(imageExportTimeout)
		defer cancel()
		go func() {
			select {
			case <-ctx.Done():
				cancel()
			case <-saveCtx.Done():
			}
		}()

		reader, err := cli.ImageSave(saveCtx, []string{ref})
		if err != nil {
			return fmt.Errorf(`读取镜像归档失败: %v`, err)
		}
		defer func() { _ = reader.Close() }()

		f, path, err := imageexport.Create(r.TaskID())
		if err != nil {
			return err
		}
		success := false
		defer func() {
			if !success {
				_ = f.Close()
				_ = imageexport.Remove(path)
			}
		}()

		total, err := copyImageArchive(ctx, reader, f, r)
		if err != nil {
			return err
		}
		if err := imageexport.Finalize(f, path); err != nil {
			return err
		}
		success = true
		r.SetArtifactPath(path)
		r.SetResult(`已导出镜像 %s（%s），保留 %d 小时，可在任务中心下载`,
			ref, humanBytes(total), int(imageexport.Retention().Hours()))
		return nil
	}
}

// copyImageArchive 流式复制 tar 包，边写边报告已写入体积。
func copyImageArchive(ctx context.Context, src io.Reader, dst *os.File, r *tasksvc.Runner) (int64, error) {
	buf := make([]byte, 1<<20)
	var total int64
	lastLog := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return total, fmt.Errorf(`写入镜像归档失败: %v`, err)
			}
			total += int64(n)
			if time.Since(lastLog) >= 2*time.Second {
				r.ReplaceLog(`image_export`, `正在写入归档：%s`, humanBytes(total))
				lastLog = time.Now()
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, fmt.Errorf(`读取镜像归档失败: %v`, readErr)
		}
	}
}

// 保证 client.ImageSaveResult 与 io.Reader 的接口契约在编译期成立。
var _ io.Reader = (client.ImageSaveResult)(nil)
