// lifecycle_docker.go 容器自启状态的只读探测（供容器感知口径的状态展示）。
//
// 服务管理页已改为仅管理宿主机服务（生命周期操作全部走 systemd，
// 见 lifecycle.go），容器启停 / 重启策略的变更由 Docker 模块负责；
// webserver / proxy 等模块按容器实例读取配置时仍需展示自启语义，
// 故保留重启策略的只读探测。
package servicemgr

import (
	"context"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// 容器自启语义的重启策略
const (
	restartPolicyAlways        = `always`
	restartPolicyUnlessStopped = `unless-stopped`
)

// 容器重启策略读取注入点（测试用；nil 时走真实 Docker Engine API）
var hookContainerRestartPolicy func(id string) (string, error)

// containerRestartPolicy 容器当前重启策略（always/unless-stopped/on-failure/no）。
// 策略即「开机自启 / 异常自恢复」的容器语义，状态页按此参数展示容器服务的自启态。
func (s *Service) containerRestartPolicy(id string) (string, error) {
	if hookContainerRestartPolicy != nil {
		return hookContainerRestartPolicy(id)
	}
	info, err := s.inspectContainer(id)
	if err != nil {
		return ``, err
	}
	return string(info.HostConfig.RestartPolicy.Name), nil
}

// inspectContainer 容器详情
func (s *Service) inspectContainer(id string) (container.InspectResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return container.InspectResponse{}, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, err
	}
	return res.Container, nil
}
