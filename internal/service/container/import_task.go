// import_task.go 镜像归档导入的后台任务化。
//
// 为什么必须任务化：归档上限 2GiB，引擎侧解包大镜像常见数分钟（单独放宽到
// 30 分钟），而前端请求超时只有 15 秒 —— 同步接口对「稍微大一点的镜像包」
// 必然失败，且失败形态最糟：前端报超时，引擎其实还在 load，用户会重复上传。
//
// 形态：上传流先落临时文件（不进内存，边传边写）→ 创建后台任务 →
// 任务内把文件流交给 Docker 引擎 ImageLoad，逐行把引擎输出写进任务日志
// （<任务ID>_docker.task），前端读日志文件即可实时看到加载进度。
package container

import (
	"context"
	"fmt"
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"go.uber.org/zap"
)

// StagedArchive 已落盘的上传归档：路径 + 原始文件名。
// 任务结束（成功 / 失败 / 取消）时由任务自身删除文件。
type StagedArchive struct {
	// Path 临时文件路径
	Path string
	// Name 原始文件名（用于后缀校验与日志展示）
	Name string
}

// NewStagedArchive 创建临时归档文件，调用方把上传流写进去。
func NewStagedArchive(name string) (*os.File, string, error) {
	f, err := os.CreateTemp(``, `gopanel-image-*.tar`)
	if err != nil {
		return nil, ``, err
	}
	return f, f.Name(), nil
}

// ImportImageTask 创建镜像导入后台任务，立即返回任务 ID。
// 同一时间只允许一个导入任务：镜像加载会长时间占满引擎 IO，并发只是互相拖慢。
func (s *Service) ImportImageTask(staged StagedArchive, endpoint string) (string, error) {
	if !supportedArchive(staged.Name) {
		_ = os.Remove(staged.Path)
		return ``, ErrUnsupportedArchive
	}
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		_ = os.Remove(staged.Path)
		return ``, err
	}
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImport,
		Name:         fmt.Sprintf(`导入镜像 [%s] · %s`, staged.Name, target.Label()),
		ResourceUuid: `image-import`,
		// 归档导入中途终止会留下部分载入的镜像层，但不影响已有镜像可用
		ForceStop: true,
		OnFinish: func(*taskdata.Task) {
			// 归档可能上 GB，任务一结束立刻回收
			if err := os.Remove(staged.Path); err != nil && !os.IsNotExist(err) {
				logger.Warn(`清理镜像归档临时文件失败`,
					zap.String(`path`, staged.Path), zap.Error(err))
			}
		},
	}, tasksvc.Step{Name: `加载镜像归档`, Fn: s.taskStepImportImage(staged, target)})
	if err != nil {
		_ = os.Remove(staged.Path)
		return ``, err
	}
	return id, nil
}

// taskStepImportImage 把临时归档流式交给引擎，逐行回传引擎输出到任务日志
func (s *Service) taskStepImportImage(staged StagedArchive, target EngineTarget) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`目标引擎：%s（%s）`, target.Label(), target.Endpoint)
		// #nosec G304 -- 路径来自服务端落盘的临时文件（非用户直传路径）
		f, err := os.Open(staged.Path)
		if err != nil {
			return fmt.Errorf(`打开归档失败: %v`, err)
		}
		defer func() { _ = f.Close() }()
		if info, statErr := f.Stat(); statErr == nil {
			r.Logf(`归档大小：%s，开始交给 Docker 引擎加载`, humanBytes(info.Size()))
		}
		loadCtx, cancel := withTimeout(importTimeout)
		defer cancel()
		// 上下文取消（用户终止任务）时把取消信号透传到引擎侧 load
		go func() {
			select {
			case <-ctx.Done():
				cancel()
			case <-loadCtx.Done():
			}
		}()
		cli, err := target.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()
		result, err := importImageWithClient(loadCtx, cli, f, staged.Name)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		// 引擎原始输出逐行写日志：加载进度与错误原因都在里面
		for _, line := range splitLogLines(result.Output) {
			r.Logf(`%s`, line)
		}
		if len(result.Loaded) == 0 {
			r.SetResult(`归档已加载，但未解析到镜像引用（可能为空归档）`)
			return nil
		}
		r.SetResult(`已载入 %d 个镜像：%s`, len(result.Loaded), joinLimited(result.Loaded, 5))
		Svc.InvalidateInfo()
		return nil
	}
}

// humanBytes 人类可读的字节数
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), "KMGTPE"[exp])
}

// joinLimited 逗号连接，最多 limit 项，超出补省略号
func joinLimited(items []string, limit int) string {
	if len(items) <= limit {
		return strings.Join(items, `, `)
	}
	return strings.Join(items[:limit], `, `) + fmt.Sprintf(` 等 %d 个`, len(items))
}
