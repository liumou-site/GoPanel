// containers.go 容器查询与生命周期操作。
package container

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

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
	// Engine 容器所属引擎类型（docker / kiri / podman）；多引擎聚合列表用。
	Engine string `json:"engine,omitempty"`
	// Owner 容器所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri）。
	Owner string `json:"owner,omitempty"`
}

// ListContainers 查询容器列表（name 为名称关键字，all 为 true 时包含已停止容器，status 为 docker 状态筛选）。
func (s *Service) ListContainers(name string, all bool, status string) ([]ContainerItem, error) {
	items, err := s.listContainersAggregated(all, status)
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	return filterContainerName(items, name), nil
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
	cli, err := s.clientForRef(id)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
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
	s.InvalidateInfo()
	return nil
}

// filterContainerName 在聚合结果上按名称关键字过滤（大小写不敏感）。
func filterContainerName(items []ContainerItem, keyword string) []ContainerItem {
	if keyword == `` {
		return items
	}
	lower := strings.ToLower(keyword)
	out := make([]ContainerItem, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), lower) {
			out = append(out, item)
		}
	}
	return out
}
