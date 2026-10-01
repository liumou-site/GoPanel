// containers.go 容器查询与生命周期操作。
package docker

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ContainerItem 容器列表项（属性语义与旧接口 docker/containers 逐个对齐）。
type ContainerItem struct {
	ID      string   `json:"id"`      // 容器 ID
	Name    string   `json:"name"`    // 容器名
	Image   string   `json:"image"`   // 镜像名
	State   string   `json:"state"`   // 容器状态（running/exited 等）
	Status  string   `json:"status"`  // 人类可读状态描述
	Ports   []string `json:"ports"`   // 端口映射摘要列表
	Created int64    `json:"created"` // 创建时间戳（秒）
}

// ListContainers 查询容器列表（name 为名称关键字，all 为 true 时包含已停止容器，status 为 docker 状态筛选）。
func (s *Service) ListContainers(name string, all bool, status string) ([]ContainerItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	opts := client.ContainerListOptions{All: all}
	if status != `` {
		opts.Filters = client.Filters{}.Add(`status`, status)
	}
	result, err := cli.ContainerList(ctx, opts)
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]ContainerItem, 0, len(result.Items))
	for _, c := range result.Items {
		item := ContainerItem{
			ID:      c.ID,
			Image:   c.Image,
			State:   string(c.State),
			Status:  c.Status,
			Created: c.Created,
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], `/`)
		}
		if name != `` && !strings.Contains(strings.ToLower(item.Name), strings.ToLower(name)) {
			continue
		}
		item.Ports = portSummary(c.Ports)
		items = append(items, item)
	}
	return items, nil
}

// portSummary 把端口映射渲染成「宿主端口:容器端口/协议」摘要。
func portSummary(ports []container.PortSummary) []string {
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		if p.PublicPort != 0 {
			out = append(out, fmt.Sprintf(`%d:%d/%s`, p.PublicPort, p.PrivatePort, p.Type))
			continue
		}
		out = append(out, fmt.Sprintf(`%d/%s`, p.PrivatePort, p.Type))
	}
	return out
}

// ContainerAction 容器生命周期操作（start / stop / restart / remove）。
func (s *Service) ContainerAction(id, action string) error {
	switch action {
	case `start`, `stop`, `restart`, `remove`:
	default:
		return fmt.Errorf(`不支持的操作: %s`, action)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return err
	}
	switch action {
	case `start`:
		_, err = cli.ContainerStart(ctx, id, client.ContainerStartOptions{})
	case `stop`:
		_, err = cli.ContainerStop(ctx, id, client.ContainerStopOptions{})
	case `restart`:
		_, err = cli.ContainerRestart(ctx, id, client.ContainerRestartOptions{})
	case `remove`:
		_, err = cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	}
	if err != nil {
		logger.Error(`容器操作失败`, zap.String(`id`, id), zap.String(`action`, action), zap.Error(err))
		return err
	}
	logger.Info(`容器操作成功`, zap.String(`id`, id), zap.String(`action`, action))
	return nil
}

// ContainerLogs 读取容器日志（tail 为最后 N 行）。
func (s *Service) ContainerLogs(id string, tail int) (string, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``, err
	}
	reader, err := cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Tail: fmt.Sprintf(`%d`, tail),
	})
	if err != nil {
		logger.Error(`读取容器日志失败`, zap.String(`id`, id), zap.Error(err))
		return ``, err
	}
	defer reader.Close()
	raw, err := readLimited(reader, maxLogBytes)
	if err != nil {
		return ``, err
	}
	return sanitizeLog(raw), nil
}
