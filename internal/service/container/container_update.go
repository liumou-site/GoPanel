// container_update.go 容器运行规格在线变更。
//
// Docker API 只允许在线修改 cgroup 资源与重启策略；端口、环境变量、挂载、
// 网络等属于创建期字段，必须重建容器。这里严格只处理可热更新字段，避免
// 前端误以为改完立即生效。
package container

import (
	"context"
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// containerRestartPolicies 复用创建流程的同一份策略白名单，避免两处漂移。

// UpdateContainer 在线更新容器 CPU / 内存 / 重启策略。
func (s *Service) UpdateContainer(opt containerdata.ContainerUpdateOptions) (containerdata.ContainerUpdateResult, error) {
	ref := strings.TrimSpace(opt.Ref)
	if strings.Compare(ref, ``) == 0 {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: 容器 ID 不能为空`, berrors.ErrInvalidInput)
	}
	if opt.NanoCPUs != nil && (*opt.NanoCPUs < 0 || *opt.NanoCPUs > 1024) {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: CPU 核数须在 0-1024 之间（0 表示不限）`, berrors.ErrInvalidInput)
	}
	if opt.MemoryBytes != nil && *opt.MemoryBytes < 0 {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: 内存上限不能为负数`, berrors.ErrInvalidInput)
	}
	if opt.MemorySwapBytes != nil && *opt.MemorySwapBytes < 0 {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: Swap 上限不能为负数`, berrors.ErrInvalidInput)
	}
	if opt.MemoryBytes != nil && opt.MemorySwapBytes != nil &&
		*opt.MemoryBytes > 0 && *opt.MemorySwapBytes > 0 && *opt.MemorySwapBytes < *opt.MemoryBytes {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: Swap 上限不能小于内存上限`, berrors.ErrInvalidInput)
	}
	policy := strings.TrimSpace(opt.RestartPolicy)
	if strings.Compare(policy, ``) != 0 && !containerRestartPolicies[policy] {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: 重启策略不支持: %s`, berrors.ErrInvalidInput, policy)
	}
	if opt.NanoCPUs == nil && opt.MemoryBytes == nil && opt.MemorySwapBytes == nil && strings.Compare(policy, ``) == 0 {
		return containerdata.ContainerUpdateResult{}, fmt.Errorf(`%w: 没有需要更新的字段`, berrors.ErrInvalidInput)
	}

	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()
	cli, err := s.clientForRef(ref)
	if err != nil {
		return containerdata.ContainerUpdateResult{}, err
	}
	defer func() { _ = cli.Close() }()

	update := client.ContainerUpdateOptions{}
	if opt.NanoCPUs != nil || opt.MemoryBytes != nil || opt.MemorySwapBytes != nil {
		resources := container.Resources{}
		if opt.NanoCPUs != nil {
			resources.NanoCPUs = int64(*opt.NanoCPUs * 1e9)
		}
		if opt.MemoryBytes != nil {
			resources.Memory = *opt.MemoryBytes
		}
		if opt.MemorySwapBytes != nil {
			resources.MemorySwap = *opt.MemorySwapBytes
		}
		update.Resources = &resources
	}
	if strings.Compare(policy, ``) != 0 {
		update.RestartPolicy = &container.RestartPolicy{Name: container.RestartPolicyMode(policy)}
	}

	res, err := cli.ContainerUpdate(ctx, ref, update)
	if err != nil {
		return containerdata.ContainerUpdateResult{}, err
	}
	s.InvalidateInfo()
	return containerdata.ContainerUpdateResult{Warnings: res.Warnings}, nil
}
