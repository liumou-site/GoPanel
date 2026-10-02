// lifecycle_docker.go 容器形态服务的生命周期操作与自启策略。
//
// 服务以 Docker 容器运行时（1Panel / 商店安装的 OpenResty 等），systemd 单元
// 不存在，生命周期操作必须走 Docker：
//
//	start / stop / restart → 容器生命周期（reload 与 restart 同义，容器无热重载）
//	enable / disable       → 重启策略 always / no（Docker 随宿主开机拉起容器，
//	                          restart=always 即「开机自启」的容器语义）
//
// 真实 Docker 调用经 hook 注入点隔离（测试注入桩，生产走 Docker Engine API）。
package servicemgr

import (
	"context"
	"fmt"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"go.uber.org/zap"
)

// 容器自启语义的重启策略
const (
	restartPolicyAlways        = `always`
	restartPolicyUnlessStopped = `unless-stopped`
	restartPolicyNo            = `no`
)

// 容器生命周期操作注入点（测试用；nil 时走真实 Docker Engine API）
var (
	hookContainerLifecycle      func(id, action string) error
	hookContainerRestartPolicy  func(id string) (string, error)
	hookContainerRestartEnabled func(id string) (bool, error)
	hookContainerSetRestart     func(id string, enabled bool) error
)

// containerLifecycle 执行容器生命周期操作（start / stop / restart）
func (s *Service) containerLifecycle(id, action string) error {
	if hookContainerLifecycle != nil {
		return hookContainerLifecycle(id, action)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return err
	}
	defer cli.Close()
	switch action {
	case `start`:
		_, err = cli.ContainerStart(ctx, id, client.ContainerStartOptions{})
	case `stop`:
		_, err = cli.ContainerStop(ctx, id, client.ContainerStopOptions{})
	case `restart`:
		_, err = cli.ContainerRestart(ctx, id, client.ContainerRestartOptions{})
	default:
		err = fmt.Errorf(`不支持的容器操作: %s`, action)
	}
	return err
}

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

// containerRestartEnabled 容器是否「开机自启」：重启策略为 always / unless-stopped
// （Docker 服务随宿主开机拉起带重启策略的容器，策略即自启语义）
func (s *Service) containerRestartEnabled(id string) (bool, error) {
	if hookContainerRestartEnabled != nil {
		return hookContainerRestartEnabled(id)
	}
	policy, err := s.containerRestartPolicy(id)
	if err != nil {
		return false, err
	}
	return policy == restartPolicyAlways || policy == restartPolicyUnlessStopped, nil
}

// containerSetRestart 设置容器自启策略（enable=always，disable=no）。
// ContainerUpdateOptions 仅暴露 Resources / RestartPolicy 两个可更新字段，
// 不会波及挂载、端口等其它容器配置。
func (s *Service) containerSetRestart(id string, enabled bool) error {
	if hookContainerSetRestart != nil {
		return hookContainerSetRestart(id, enabled)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return err
	}
	defer cli.Close()
	name := restartPolicyNo
	if enabled {
		name = restartPolicyAlways
	}
	_, err = cli.ContainerUpdate(ctx, id, client.ContainerUpdateOptions{
		RestartPolicy: &container.RestartPolicy{Name: container.RestartPolicyMode(name)},
	})
	return err
}

// inspectContainer 容器详情
func (s *Service) inspectContainer(id string) (container.InspectResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return container.InspectResponse{}, err
	}
	defer cli.Close()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, err
	}
	return res.Container, nil
}

// logContainerAction 容器操作留痕（与 systemd 路径同一日志口径）
func logContainerAction(service, id, action string) {
	logger.Info(`执行服务生命周期操作（容器）`,
		zap.String(`service`, service), zap.String(`container`, id), zap.String(`action`, action))
}
