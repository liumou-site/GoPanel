// infra.go 镜像 / 网络 / 卷 查询与删除。
package container

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ImageItem 镜像列表项。
type ImageItem struct {
	ID        string   `json:"id"`         // 镜像 ID
	Tags      []string `json:"tags"`       // 镜像标签列表
	SizeBytes int64    `json:"size_bytes"` // 镜像大小（字节）
	Created   int64    `json:"created"`    // 创建时间戳（秒）
	// Engine 镜像所属引擎类型（docker / kiri / podman / nerdctl）；聚合列表用。
	Engine string `json:"engine,omitempty"`
	// Owner 镜像所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri）。
	Owner string `json:"owner,omitempty"`
	// Endpoint 镜像所属引擎端点；聚合列表的操作按它路由回正确引擎。
	Endpoint string `json:"endpoint,omitempty"`
}

// ListImages 查询镜像列表（name 为标签关键字；dangling 为 true/false 时分别
// 只保留未打标签的悬空镜像 / 已打标签镜像，其余值不过滤）。
func (s *Service) ListImages(name, dangling string) ([]ImageItem, error) {
	return s.ListImagesAt(``, name, dangling)
}

// ListImagesAt 查询指定引擎的镜像列表；endpoint 为空时使用当前默认引擎。
// 创建容器弹窗需要按目标引擎加载镜像，不能把 Docker 的镜像列表给 Podman 用。
func (s *Service) ListImagesAt(endpoint, name, dangling string) ([]ImageItem, error) {
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	items, err := listImagesAtTarget(target, name, dangling)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Engine = target.Kind
		items[i].Owner = target.Owner
		items[i].Endpoint = target.Endpoint
	}
	return items, nil
}

// listImagesAtTarget 查询单个引擎端点的镜像；不附带归属元数据，由调用方补齐。
func listImagesAtTarget(target EngineTarget, name, dangling string) ([]ImageItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	result, err := cli.ImageList(ctx, client.ImageListOptions{All: false})
	if err != nil {
		logger.Error(`查询镜像列表失败`, zap.Error(err), zap.String(`endpoint`, target.Endpoint))
		return nil, err
	}
	items := make([]ImageItem, 0, len(result.Items))
	for _, img := range result.Items {
		item := ImageItem{ID: img.ID, Tags: img.RepoTags, SizeBytes: img.Size, Created: img.Created}
		if strings.Compare(name, ``) != 0 && !matchImageName(item.Tags, name) {
			continue
		}
		if !matchImageDangling(item.Tags, dangling) {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}

// matchImageName 判断镜像标签是否包含筛选关键字。
func matchImageName(tags []string, name string) bool {
	lower := strings.ToLower(name)
	for _, t := range tags {
		if strings.Contains(strings.ToLower(t), lower) {
			return true
		}
	}
	return false
}

// matchImageDangling 悬空镜像筛选：无 RepoTags 即悬空。
// dangling=true 只保留悬空，false 只保留已打标签，其余不过滤。
func matchImageDangling(tags []string, dangling string) bool {
	switch strings.ToLower(strings.TrimSpace(dangling)) {
	case `true`:
		return len(tags) == 0
	case `false`:
		return len(tags) > 0
	}
	return true
}

// RemoveImage 删除镜像（force 为 true 时强制删除）。
func (s *Service) RemoveImage(id string) error {
	return s.RemoveImageAt(``, id)
}

// RemoveImageAt 删除指定引擎端点上的镜像；endpoint 为空时使用默认引擎。
// 聚合镜像列表包含多个引擎，删除必须按列表行的 endpoint 路由，否则会把
// Docker 的删除请求发到 Podman 上（或反过来）。
func (s *Service) RemoveImageAt(endpoint, id string) error {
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
	if _, err := cli.ImageRemove(ctx, id, client.ImageRemoveOptions{Force: true}); err != nil {
		logger.Error(`删除镜像失败`, zap.String(`id`, id), zap.String(`endpoint`, target.Endpoint), zap.Error(err))
		return err
	}
	logger.Info(`删除镜像成功`, zap.String(`id`, id))
	s.InvalidateInfo()
	return nil
}

// NetworkItem 网络列表项。
type NetworkItem struct {
	ID             string   `json:"id"`              // 网络 ID
	Name           string   `json:"name"`            // 网络名
	Driver         string   `json:"driver"`          // 网络驱动（bridge/overlay）
	Scope          string   `json:"scope"`           // 网络作用域（local/swarm）
	Subnets        []string `json:"subnets"`         // IPAM 子网（CIDR，空表示由 Docker 自动分配）
	IPv4           bool     `json:"ipv4"`            // 是否启用 IPv4
	IPv6           bool     `json:"ipv6"`            // 是否启用 IPv6
	Internal       bool     `json:"internal"`        // 是否仅允许内部互联
	Attachable     bool     `json:"attachable"`      // 是否允许手动接入（swarm 语义）
	Builtin        bool     `json:"builtin"`         // 是否 Docker 自带网络（bridge/host/none）
	ContainerCount int64    `json:"container_count"` // 已接入容器数（-1 表示统计不可用）
	Created        string   `json:"created"`         // 创建时间（RFC3339，未提供时为空）
	// Engine / Owner / Endpoint 归属信息，聚合列表用于展示与操作路由。
	Engine   string `json:"engine,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

// ListNetworks 查询网络列表（附子网开关、内置标识与接入容器数）。
func (s *Service) ListNetworks() ([]NetworkItem, error) {
	return s.ListNetworksAt(``)
}

// ListNetworksAt 查询指定引擎的网络列表；endpoint 为空时使用当前默认引擎。
func (s *Service) ListNetworksAt(endpoint string) ([]NetworkItem, error) {
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	items, err := listNetworksAtTarget(target)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Engine = target.Kind
		items[i].Owner = target.Owner
		items[i].Endpoint = target.Endpoint
	}
	return items, nil
}

// listNetworksAtTarget 查询单个引擎端点的网络列表；归属字段由调用方补齐。
//
// LXC 没有引擎内部网络对象，容器的网卡直接桥在宿主机桥接口上，所以走
// 宿主机桥探测而不是 Docker 语义（否则只能返回空列表）。
func listNetworksAtTarget(target EngineTarget) ([]NetworkItem, error) {
	if strings.Compare(target.Kind, settingsdata.KindLXC) == 0 {
		return listLXCBridgeItems()
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	result, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		logger.Error(`查询网络列表失败`, zap.Error(err), zap.String(`endpoint`, target.Endpoint))
		return nil, err
	}
	idx := loadInfraIndex(ctx, cli)
	items := make([]NetworkItem, 0, len(result.Items))
	for i := range result.Items {
		items = append(items, buildNetworkItem(&result.Items[i], idx))
	}
	return items, nil
}

// networkSubnetTexts 提取网络的 IPAM 子网文本（供创建容器时提示可用网段）。
func networkSubnetTexts(cfgs []network.IPAMConfig) []string {
	out := make([]string, 0, len(cfgs))
	for _, c := range cfgs {
		if c.Subnet.IsValid() {
			out = append(out, c.Subnet.String())
		}
	}
	return out
}

// VolumeItem 卷列表项。
type VolumeItem struct {
	Name       string   `json:"name"`         // 卷名
	Driver     string   `json:"driver"`       // 卷驱动
	Mountpoint string   `json:"mountpoint"`   // 宿主机挂载点
	CreatedAt  string   `json:"created_at"`   // 创建时间（RFC3339，未提供时为空）
	Labels     []string `json:"labels"`       // 标签（KEY=VALUE）
	SizeBytes  int64    `json:"size_bytes"`   // 占用空间（字节，-1 表示未统计）
	RefCount   int64    `json:"ref_count"`    // 引用容器数（-1 表示未统计）
	InUse      bool     `json:"in_use"`       // 是否被容器引用（in_use_known=false 时无意义）
	InUseKnown bool     `json:"in_use_known"` // 使用状态是否有依据（容器挂载索引或 system df 至少取到一样）
	// Engine / Owner / Endpoint 归属信息，聚合列表用于展示与操作路由。
	Engine   string `json:"engine,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

// ListVolumes 查询卷列表（附创建时间、标签、占用空间与引用容器数）。
//
// 占用空间与引用数取自 `system df`，容器引用明细取自一次容器列表；
// 两者任一失败只降级为「未统计」，不影响卷本身的可读性。
func (s *Service) ListVolumes() ([]VolumeItem, error) {
	return s.ListVolumesAt(``)
}

// ListVolumesAt 查询指定引擎端点的卷列表；endpoint 为空时使用默认引擎。
func (s *Service) ListVolumesAt(endpoint string) ([]VolumeItem, error) {
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	items, err := listVolumesAtTarget(target)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Engine = target.Kind
		items[i].Owner = target.Owner
		items[i].Endpoint = target.Endpoint
	}
	return items, nil
}

// listVolumesAtTarget 查询单个引擎端点的卷列表；归属字段由调用方补齐。
func listVolumesAtTarget(target EngineTarget) ([]VolumeItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	result, err := cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		logger.Error(`查询卷列表失败`, zap.Error(err), zap.String(`endpoint`, target.Endpoint))
		return nil, err
	}
	idx := loadInfraIndex(ctx, cli)
	usage := loadVolumeUsage(ctx, cli)
	items := make([]VolumeItem, 0, len(result.Items))
	for i := range result.Items {
		items = append(items, buildVolumeItem(&result.Items[i], idx, usage))
	}
	return items, nil
}
