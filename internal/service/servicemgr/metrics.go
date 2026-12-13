// metrics.go 服务容器进程信息（供网站网关详情复用）。
package servicemgr

import (
	"context"

	"github.com/moby/moby/client"
)

// ContainerPID 返回服务容器 init 进程在宿主机上的 PID。
// 容器已停止、远程引擎或 API 不可达时返回 0 与错误，由调用方降级展示。
func (s *Service) ContainerPID(id string) (int, error) {
	if hookContainerPID != nil {
		return hookContainerPID(id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClientFor(id)
	if err != nil {
		return 0, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return 0, err
	}
	if res.Container.State == nil {
		return 0, nil
	}
	return res.Container.State.Pid, nil
}

// hookContainerPID 测试注入点。
var hookContainerPID func(id string) (int, error)
