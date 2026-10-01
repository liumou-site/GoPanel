// compose_action.go 编排项目操作（start / stop / down）。
package docker

import (
	"fmt"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ComposeAction 对编排项目执行操作（start / stop / down）。
//   - start：启动项目下所有已停止容器
//   - stop：停止项目下所有运行中容器
//   - down：强制删除项目下所有容器
func (s *Service) ComposeAction(project, action string) error {
	switch action {
	case `start`, `stop`, `down`:
	default:
		return fmt.Errorf(`不支持的操作: %s`, action)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return err
	}
	// 遍历全部容器后按 project label 过滤（避免依赖 Filters 类型差异）
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{
		All: true,
	})
	if err != nil {
		logger.Error(`查询编排项目容器失败`, zap.String(`project`, project), zap.Error(err))
		return err
	}
	for _, c := range containers.Items {
		if c.Labels[composeLabelProject] != project {
			continue
		}
		switch action {
		case `start`:
			if c.State != `running` {
				_, err = cli.ContainerStart(ctx, c.ID, client.ContainerStartOptions{})
			}
		case `stop`:
			if c.State == `running` {
				_, err = cli.ContainerStop(ctx, c.ID, client.ContainerStopOptions{})
			}
		case `down`:
			_, err = cli.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true})
		}
		if err != nil {
			logger.Error(`编排操作失败`,
				zap.String(`project`, project), zap.String(`action`, action),
				zap.String(`container`, c.ID), zap.Error(err))
			return err
		}
	}
	logger.Info(`编排操作成功`, zap.String(`project`, project), zap.String(`action`, action))
	return nil
}
