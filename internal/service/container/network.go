// network.go 网络管理：创建 / 删除 / 连接容器 / 断开容器。
//
// 与 infra.go 的只读查询、infra_clean.go 的「清理未使用网络」互补，补齐
// 网络的写操作。入参组装（IPAM 子网 / IPv4 / IPv6 / 驱动选项）见
// network_spec.go 的纯函数，由单测覆盖映射关系。
package container

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// NetworkCreateInput 创建网络入参。
//
// IPv4 / IPv6 各自独立：勾选后 `*_subnet` 留空则由 Docker 自动分配，
// 填了则按给定 CIDR 建网（v6 需 daemon 开启 ip6tables / experimental）。
type NetworkCreateInput struct {
	Name     string `json:"name"`     // 网络名（必填，唯一）
	Driver   string `json:"driver"`   // 驱动（默认 bridge）
	Internal bool   `json:"internal"` // 是否仅允许内部互联

	IPv4        *bool  `json:"ipv4"`         // 是否启用 IPv4（未传=按 Docker 默认，即启用）
	IPv4Subnet  string `json:"ipv4_subnet"`  // IPv4 子网 CIDR（可空=自动分配）
	IPv4Gateway string `json:"ipv4_gateway"` // IPv4 网关（可空）

	IPv6        *bool  `json:"ipv6"`         // 是否启用 IPv6（未传=不启用）
	IPv6Subnet  string `json:"ipv6_subnet"`  // IPv6 子网 CIDR（可空=自动分配）
	IPv6Gateway string `json:"ipv6_gateway"` // IPv6 网关（可空）

	Options []ContainerCreateKV `json:"options"` // 驱动选项（KEY=VALUE）
	Labels  []ContainerCreateKV `json:"labels"`  // 标签（KEY=VALUE）
}

// NetworkCreateResult 创建网络结果。
type NetworkCreateResult struct {
	ID      string   `json:"id"`      // 新建网络 ID
	Name    string   `json:"name"`    // 网络名
	Warning []string `json:"warning"` // Docker 返回的告警
}

// CreateNetwork 创建网络：在默认引擎上创建（创建本身很快，不任务化）。
func (s *Service) CreateNetwork(in *NetworkCreateInput) (*NetworkCreateResult, error) {
	return s.CreateNetworkAt(``, in)
}

// CreateNetworkAt 在指定引擎端点上创建网络；endpoint 为空时使用默认引擎。
func (s *Service) CreateNetworkAt(endpoint string, in *NetworkCreateInput) (*NetworkCreateResult, error) {
	opts, err := buildNetworkCreateOptions(in)
	if err != nil {
		return nil, err
	}
	// 勾了 IPv6 但 daemon 没开：先在面板侧拦下并指路，别等 Docker 用
	// 「找不到可用地址池」这种结果导向的话把用户引到错误的地方去。
	if err := s.checkIPv6Available(ipv6Requested(in)); err != nil {
		logger.Warn(`创建网络前置校验未通过`, zap.String(`name`, in.Name), zap.Error(err))
		return nil, err
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.NetworkCreate(ctx, in.Name, opts)
	if err != nil {
		logger.Error(`创建网络失败`, zap.String(`name`, in.Name), zap.Error(err))
		return nil, classifyNetworkError(err)
	}
	logger.Info(`创建网络成功`, zap.String(`name`, in.Name), zap.String(`id`, res.ID))
	s.InvalidateInfo()
	return &NetworkCreateResult{ID: res.ID, Name: in.Name, Warning: res.Warning}, nil
}

// RemoveNetwork 删除网络（按 ID 或名称；被容器占用时由引擎拒绝）。
func (s *Service) RemoveNetwork(ref string) error {
	return s.RemoveNetworkAt(``, ref)
}

// RemoveNetworkAt 删除指定引擎端点上的网络；聚合列表按行 endpoint 路由。
func (s *Service) RemoveNetworkAt(endpoint, ref string) error {
	if strings.Compare(strings.TrimSpace(ref), ``) == 0 {
		return fmt.Errorf(`网络不能为空`)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.NetworkRemove(ctx, ref, client.NetworkRemoveOptions{}); err != nil {
		logger.Error(`删除网络失败`, zap.String(`id`, ref), zap.Error(err))
		return classifyNetworkError(err)
	}
	logger.Info(`删除网络成功`, zap.String(`id`, ref))
	s.InvalidateInfo()
	return nil
}

// NetworkConnectInput 连接 / 断开容器的入参。
type NetworkConnectInput struct {
	Container   string   `json:"container"`    // 容器名或 ID（必填）
	IPv4Address string   `json:"ipv4_address"` // 指定 IPv4（可空=自动分配）
	IPv6Address string   `json:"ipv6_address"` // 指定 IPv6（可空=自动分配）
	Aliases     []string `json:"aliases"`      // 网络内别名
}

// ConnectNetwork 把容器接入默认引擎上的网络（可指定静态地址与别名）。
func (s *Service) ConnectNetwork(ref string, in *NetworkConnectInput) error {
	return s.ConnectNetworkAt(``, ref, in)
}

// ConnectNetworkAt 在指定引擎端点上把容器接入网络。
func (s *Service) ConnectNetworkAt(endpoint, ref string, in *NetworkConnectInput) error {
	if strings.Compare(strings.TrimSpace(ref), ``) == 0 {
		return fmt.Errorf(`网络不能为空`)
	}
	if in == nil || strings.Compare(strings.TrimSpace(in.Container), ``) == 0 {
		return fmt.Errorf(`容器不能为空`)
	}
	ep, err := buildEndpointSettings(in)
	if err != nil {
		return err
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.NetworkConnect(ctx, ref, client.NetworkConnectOptions{
		Container: in.Container, EndpointConfig: ep,
	}); err != nil {
		logger.Error(`连接容器到网络失败`, zap.String(`network`, ref), zap.String(`container`, in.Container), zap.Error(err))
		return classifyNetworkError(err)
	}
	logger.Info(`连接容器到网络成功`, zap.String(`network`, ref), zap.String(`container`, in.Container))
	s.InvalidateInfo()
	return nil
}

// DisconnectNetwork 把容器从默认引擎上的网络断开（force 为 true 时强制断开）。
func (s *Service) DisconnectNetwork(ref, container string, force bool) error {
	return s.DisconnectNetworkAt(``, ref, container, force)
}

// DisconnectNetworkAt 在指定引擎端点上断开容器与网络的连接。
func (s *Service) DisconnectNetworkAt(endpoint, ref, container string, force bool) error {
	if strings.Compare(strings.TrimSpace(ref), ``) == 0 {
		return fmt.Errorf(`网络不能为空`)
	}
	if strings.Compare(strings.TrimSpace(container), ``) == 0 {
		return fmt.Errorf(`容器不能为空`)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.NetworkDisconnect(ctx, ref, client.NetworkDisconnectOptions{
		Container: container, Force: force,
	}); err != nil {
		logger.Error(`断开容器与网络失败`, zap.String(`network`, ref), zap.String(`container`, container), zap.Error(err))
		return classifyNetworkError(err)
	}
	logger.Info(`断开容器与网络成功`, zap.String(`network`, ref), zap.String(`container`, container))
	s.InvalidateInfo()
	return nil
}
