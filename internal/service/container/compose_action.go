// compose_action.go 编排项目操作（start / stop / down）。
package container

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
	return s.ComposeActionAt(project, action, ``)
}

// ComposeActionAt 在指定引擎上对编排项目执行操作（start / stop / down）。
func (s *Service) ComposeActionAt(project, action, endpoint string) error {
	switch action {
	case `start`, `stop`, `down`:
	default:
		return fmt.Errorf(`不支持的操作: %s`, action)
	}
	target, err := composeTarget(endpoint)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := target.client()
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
	return s.ComposeDeleteAt(project, removeFiles, removeDir, ``)
}

// ComposeDeleteOptions 删除编排项目的勾选选项（参数结构体，控制函数参数个数）。
type ComposeDeleteOptions struct {
	Project      string // 编排项目名
	RemoveFiles  bool   // 同时删除编排配置文件
	RemoveDir    bool   // 同时删除编排目录（仅面板管理的编排）
	RemoveImages bool   // 同时删除编排声明的镜像（仍被其他容器使用的自动保留）
	Endpoint     string // 目标引擎端点（留空=默认引擎）
}

// ComposeDeleteAt 在指定引擎上删除编排项目。
func (s *Service) ComposeDeleteAt(project string, removeFiles, removeDir bool, endpoint string) error {
	return s.ComposeDeleteWithOptions(ComposeDeleteOptions{
		Project: project, RemoveFiles: removeFiles, RemoveDir: removeDir, Endpoint: endpoint,
	})
}

// ComposeDeleteWithOptions 按完整选项删除编排项目。
func (s *Service) ComposeDeleteWithOptions(opts ComposeDeleteOptions) error {
	project := opts.Project
	target, err := composeTarget(opts.Endpoint)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	configs, workDirs, containerImages, count, err := removeComposeContainers(ctx, cli, project)
	if err != nil {
		return err
	}
	if count == 0 {
		// 无容器（自定义编排尚未启动 / 容器已被外部删除）：仅删文件/目录/镜像
		if !opts.RemoveFiles && !opts.RemoveDir && !opts.RemoveImages {
			return fmt.Errorf(`编排项目 %s 不存在或已无容器`, project)
		}
		if configs, workDirs, err = s.composeOrphanTargets(project, opts.Endpoint); err != nil {
			return err
		}
	}
	if opts.RemoveImages {
		refs := composeDeleteImageRefs(configs, target, containerImages)
		removeComposeImages(ctx, cli, project, refs)
	}
	if opts.RemoveFiles {
		if err := removeComposeConfigFiles(project, configs); err != nil {
			return err
		}
	}
	logger.Info(`编排容器已清理`, zap.String(`project`, project), zap.Int(`containers`, count))
	s.InvalidateInfo()
	if !opts.RemoveDir {
		return nil
	}
	return removeComposeDirs(project, workDirs)
}

// removeComposeContainers 停止并删除项目下所有容器，同时收集配置文件和目录。
func removeComposeContainers(ctx context.Context, cli *client.Client, project string) (configs, workDirs, images map[string]struct{}, count int, err error) {
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询编排项目容器失败`, zap.String(`project`, project), zap.Error(err))
		return nil, nil, nil, 0, err
	}
	configs = map[string]struct{}{}
	workDirs = map[string]struct{}{}
	images = map[string]struct{}{}
	for _, c := range containers.Items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue
		}
		count++
		if image := strings.TrimSpace(c.Image); strings.Compare(image, ``) != 0 {
			images[image] = struct{}{}
		}
		if strings.Compare(string(c.State), `running`) == 0 {
			if _, serr := cli.ContainerStop(ctx, c.ID, client.ContainerStopOptions{}); serr != nil {
				logger.Error(`编排容器停止失败`,
					zap.String(`project`, project), zap.String(`container`, c.ID), zap.Error(serr))
				return nil, nil, nil, 0, serr
			}
		}
		if _, rerr := cli.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true}); rerr != nil {
			logger.Error(`编排容器删除失败`,
				zap.String(`project`, project), zap.String(`container`, c.ID), zap.Error(rerr))
			return nil, nil, nil, 0, rerr
		}
		for _, f := range strings.Split(c.Labels[composeLabelConfigFiles], `,`) {
			if f = strings.TrimSpace(f); strings.Compare(f, ``) != 0 {
				configs[f] = struct{}{}
			}
		}
		if wd := c.Labels[composeLabelWorkingDir]; strings.Compare(wd, ``) != 0 {
			workDirs[wd] = struct{}{}
		}
	}
	return configs, workDirs, images, count, nil
}

// composeOrphanTargets 无容器项目的删除目标：配置文件路径 + 面板工作目录。
func (s *Service) composeOrphanTargets(project, endpoint string) (map[string]struct{}, map[string]struct{}, error) {
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return nil, nil, err
	}
	if strings.Compare(configPath, ``) == 0 {
		return nil, nil, fmt.Errorf(`编排项目 %s 不存在或已无容器`, project)
	}
	configs := map[string]struct{}{configPath: {}}
	workDirs := map[string]struct{}{}
	if dir := filepath.Dir(configPath); util.WithinPanelWorkDir(dir) {
		workDirs[dir] = struct{}{}
	}
	return configs, workDirs, nil
}

// removeComposeConfigFiles 删除勾选的编排配置文件（外部编排目录内其他文件不动）。
func removeComposeConfigFiles(project string, configs map[string]struct{}) error {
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
	return nil
}

// removeComposeDirs 删除面板管理编排的目录（目录必须位于面板工作目录内）。
func removeComposeDirs(project string, dirs map[string]struct{}) error {
	for dir := range dirs {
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
