// build_cache.go Docker 构建缓存清理。
package container

import (
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// BuildCachePruneResult 构建缓存清理结果。
type BuildCachePruneResult struct {
	Deleted        int    `json:"deleted"`         // 已删除缓存记录数
	ReclaimedBytes uint64 `json:"reclaimed_bytes"` // 实际释放空间（字节）
}

// PruneBuildCache 清理未被构建引用的 Docker 构建缓存。
//
// 不传 All，保持 `docker builder prune` 的默认语义：只删除未使用缓存，
// 仍在被构建引用的记录保留。构建缓存可能很大，清理需要遍历数据根，沿用
// system df 的宽超时；连续点击由 buildCacheMu 串行化，避免并发 prune 互踩。
func (s *Service) PruneBuildCache() (*BuildCachePruneResult, error) {
	s.buildCacheMu.Lock()
	defer s.buildCacheMu.Unlock()

	ctx, cancel := withTimeout(spaceTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()

	out, err := cli.BuildCachePrune(ctx, client.BuildCachePruneOptions{})
	if err != nil {
		logger.Error(`清理 Docker 构建缓存失败`, zap.Error(err))
		return nil, err
	}
	return &BuildCachePruneResult{
		Deleted:        len(out.Report.CachesDeleted),
		ReclaimedBytes: out.Report.SpaceReclaimed,
	}, nil
}
