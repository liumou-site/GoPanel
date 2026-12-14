// build_cache_task.go Docker 构建缓存清理的后台任务化。
//
// 为什么任务化：构建缓存可能非常大，prune 需要遍历数据根目录统计并逐条
// 删除，缓存大时耗时可达分钟级；同步接口没有进度，超时后用户也不知道
// 清理有没有完成。改为后台任务后立即返回任务 ID，结果摘要写入任务记录。
package container

import (
	"context"
	"math"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// PruneBuildCacheTask 创建「清理构建缓存」后台任务，立即返回任务 ID。
// 固定资源键防重入：同时只允许一个清理任务（服务层 buildCacheMu 串行化兜底）。
func (s *Service) PruneBuildCacheTask() (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateBuildCachePrune,
		Name:         `清理 Docker 构建缓存`,
		ResourceUuid: `docker-build-cache-prune`,
		// 中途取消只会留下未清理完的缓存，无副作用
		ForceStop: true,
	}, tasksvc.Step{Name: `清理未被构建引用的缓存`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		res, err := s.PruneBuildCache()
		if err != nil {
			return err
		}
		r.SetResult(`已清理 %d 条构建缓存记录，释放空间 %s`, res.Deleted, humanBytesClamped(res.ReclaimedBytes))
		return nil
	}})
}

// humanBytesClamped 把回收字节数转成人类可读大小。
// humanBytes 收 int64，而 docker 统计给的是 uint64；超过 int64 上限时先钳到
// 上限再换算，避免转换溢出成负数把「释放空间」显示错。
func humanBytesClamped(v uint64) string {
	if v > math.MaxInt64 {
		v = math.MaxInt64
	}
	return humanBytes(int64(v)) // #nosec G115 -- 上面已钳到 MaxInt64，不会溢出
}
