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
	ID          string   `json:"id"`                     // 引擎侧容器 ID（Docker hash / LXC 名称）
	ContainerID int64    `json:"container_id,omitempty"` // 面板数字 ID（LXC 从 100 自增）
	Name        string   `json:"name"`                   // 容器名
	Image       string   `json:"image"`                  // 镜像名
	State       string   `json:"state"`                  // 容器状态（running/exited 等）
	Status      string   `json:"status"`                 // 人类可读状态描述
	Ports       []string `json:"ports"`                  // 端口映射摘要列表
	Created     int64    `json:"created"`                // 创建时间戳（秒）
	// Engine 容器所属引擎类型（docker / kiri / podman）；多引擎聚合列表用。
	Engine string `json:"engine,omitempty"`
	// Owner 容器所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri）。
	Owner string `json:"owner,omitempty"`
	// EgressBlocked 是否已开启“禁止主动出站”（当前仅 Docker bridge 容器支持）。
	EgressBlocked bool `json:"egress_blocked"`
	// CPUCores LXC 容器绑定的逻辑核数量（0 表示不限；其他引擎为空）。
	CPUCores int `json:"cpu_cores,omitempty"`
	// MemoryBytes LXC 容器内存上限字节数（0 表示不限；其他引擎为空）。
	MemoryBytes int64 `json:"memory_bytes,omitempty"`
	// MemorySwapBytes LXC 容器 swap 上限字节数（0 表示不限）。
	MemorySwapBytes int64 `json:"memory_swap_bytes,omitempty"`
}

// DegradedTarget 聚合列表里本轮不可达的引擎端点。
type DegradedTarget struct {
	Endpoint string `json:"endpoint"` // 端点地址
	Kind     string `json:"kind"`     // 引擎类型（docker / kiri / podman）
	Owner    string `json:"owner"`    // 端点所属宿主用户（可空）
	Reason   string `json:"reason"`   // 不可达原因（引擎原始错误）
}

// ContainerListResult 容器列表响应：items 为聚合后的容器，degraded 为本轮
// 不可达的引擎端点。部分引擎失败不算整体失败，但必须显式告知 —— 多用户
// rootless 引擎随用户会话起停，「列表少了东西」静默发生时最误导排查。
type ContainerListResult struct {
	Items    []ContainerItem  `json:"items"`
	Degraded []DegradedTarget `json:"degraded,omitempty"`
}

// ListContainersResult 查询容器列表与降级信息（HTTP 接口用）。
func (s *Service) ListContainersResult(name string, all bool, status string) (*ContainerListResult, error) {
	return s.ListContainersResultFiltered(name, all, status, ``)
}

// ListContainersResultFiltered 查询列表并按 engine 类型收敛端点；engine
// 留空时按「默认显示引擎」设置收敛。筛选在聚合前完成，指定 Kiri 时不会再
// 探测 Docker，也就不会把其他引擎的故障塞进 degraded 提醒。
func (s *Service) ListContainersResultFiltered(name string, all bool, status, engine string) (*ContainerListResult, error) {
	items, degraded, err := s.listContainersForDisplay(all, status, engine)
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	return &ContainerListResult{
		Items:    filterContainerName(items, name),
		Degraded: degraded,
	}, nil
}

// ListContainers 查询容器列表（name 为名称关键字，all 为 true 时包含已停止容器，status 为 docker 状态筛选）。
// 内部调用方（AI 助手上下文 / 删除任务）只关心容器本身，不关心降级信息。
func (s *Service) ListContainers(name string, all bool, status string) ([]ContainerItem, error) {
	items, _, err := s.listContainersAggregated(all, status)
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
	if strings.Compare(keyword, ``) == 0 {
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
