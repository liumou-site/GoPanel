// lifecycle_docker.go 容器自启状态的只读探测（供容器感知口径的状态展示）。
//
// 服务管理页的状态探测已容器感知（见 service.go），但生命周期操作仍全部
// 走 systemd（见 lifecycle.go），容器启停 / 重启策略的变更由 Docker 模块负责；
// 服务卡片与 webserver / proxy 需要展示容器自启语义，故保留重启策略只读探测。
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
	// 容器可能来自默认引擎之外的 Docker / Kiri / Podman：listAllContainers
	// 已登记容器归属端点，必须按容器实际所属端点 Inspect，否则默认引擎是
	// LXC/Kiri 时读不到 Docker 容器的重启策略（自启状态误报为未开启）。
	cli, err := s.newDockerClientFor(id)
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
