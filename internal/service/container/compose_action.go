// compose_action.go 编排项目操作（start / stop / down）。
package container

import (
	"fmt"
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"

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
	defer func() { _ = cli.Close() }()
	// 遍历全部容器后按 project label 过滤（避免依赖 Filters 类型差异）
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{
		All: true,
	})
	if err != nil {
		logger.Error(`查询编排项目容器失败`, zap.String(`project`, project), zap.Error(err))
		return err
	}
	for _, c := range containers.Items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue
		}
		switch action {
		case `start`:
			if strings.Compare(string(c.State), `running`) != 0 {
				_, err = cli.ContainerStart(ctx, c.ID, client.ContainerStartOptions{})
			}
		case `stop`:
			if strings.Compare(string(c.State), `running`) == 0 {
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
	s.InvalidateInfo()
	return nil
}

// ComposeDelete 删除编排项目：容器清理（等效 docker compose stop + rm：
// 运行中容器先停止、全部容器强制删除，总是执行）。
// removeFiles 为 true 时删除编排配置文件（compose yml；仅删除文件本身，
// 不动目录内其他文件）——面板管理的编排默认删除，外部编排默认保留；
// removeDir 为 true 时删除编排目录（仅对面板管理的编排生效：目录必须位于
// 面板工作目录内，服务端强制校验，防止误删任意外部目录）。
func (s *Service) ComposeDelete(project string, removeFiles, removeDir bool) error {
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询编排项目容器失败`, zap.String(`project`, project), zap.Error(err))
		return err
	}
	configs := map[string]struct{}{}
	workDirs := map[string]struct{}{}
	count := 0
	for _, c := range containers.Items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue
		}
		count++
		if strings.Compare(string(c.State), `running`) == 0 {
			if _, err := cli.ContainerStop(ctx, c.ID, client.ContainerStopOptions{}); err != nil {
				logger.Error(`编排容器停止失败`,
					zap.String(`project`, project), zap.String(`container`, c.ID), zap.Error(err))
				return err
			}
		}
		if _, err := cli.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true}); err != nil {
			logger.Error(`编排容器删除失败`,
				zap.String(`project`, project), zap.String(`container`, c.ID), zap.Error(err))
			return err
		}
		if cfg := c.Labels[composeLabelConfigFiles]; strings.Compare(cfg, ``) != 0 {
			for _, f := range strings.Split(cfg, `,`) {
				if f = strings.TrimSpace(f); strings.Compare(f, ``) != 0 {
					configs[f] = struct{}{}
				}
			}
		}
		if wd := c.Labels[composeLabelWorkingDir]; strings.Compare(wd, ``) != 0 {
			workDirs[wd] = struct{}{}
		}
	}
	if count == 0 {
		return fmt.Errorf(`编排项目 %s 不存在或已无容器`, project)
	}
	// 删除编排配置文件本身（勾选时；外部编排目录内的其他文件一律不动）
	if removeFiles {
		removed := make([]string, 0, len(configs))
		for f := range configs {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				logger.Error(`编排配置文件删除失败`,
					zap.String(`project`, project), zap.String(`file`, f), zap.Error(err))
				return err
			}
			removed = append(removed, f)
		}
		logger.Info(`编排配置文件已删除`,
			zap.String(`project`, project), zap.Strings(`configs`, removed))
	}
	logger.Info(`编排容器已清理`, zap.String(`project`, project), zap.Int(`containers`, count))
	s.InvalidateInfo()
	if !removeDir {
		return nil
	}
	// 目录删除仅限面板管理的编排（目录必须位于面板工作目录内）
	for dir := range workDirs {
		if !util.WithinPanelWorkDir(dir) {
			return fmt.Errorf(`编排目录 %s 不在面板工作目录内，不允许整目录删除`, dir)
		}
		if err := os.RemoveAll(dir); err != nil {
			logger.Error(`编排目录删除失败`, zap.String(`project`, project), zap.String(`dir`, dir), zap.Error(err))
			return err
		}
		logger.Info(`编排目录已删除`, zap.String(`project`, project), zap.String(`dir`, dir))
	}
	return nil
}
