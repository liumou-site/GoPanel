// infra.go 镜像 / 网络 / 卷 查询与删除。
package docker

import (
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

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
}

// ListImages 查询镜像列表（name 为标签关键字；dangling 为 true/false 时分别
// 只保留未打标签的悬空镜像 / 已打标签镜像，其余值不过滤）。
func (s *Service) ListImages(name, dangling string) ([]ImageItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	result, err := cli.ImageList(ctx, client.ImageListOptions{All: false})
	if err != nil {
		logger.Error(`查询镜像列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]ImageItem, 0, len(result.Items))
	for _, img := range result.Items {
		item := ImageItem{ID: img.ID, Tags: img.RepoTags, SizeBytes: img.Size, Created: img.Created}
		if name != `` && !matchImageName(item.Tags, name) {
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
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return err
	}
	if _, err := cli.ImageRemove(ctx, id, client.ImageRemoveOptions{Force: true}); err != nil {
		logger.Error(`删除镜像失败`, zap.String(`id`, id), zap.Error(err))
		return err
	}
	logger.Info(`删除镜像成功`, zap.String(`id`, id))
	return nil
}

// NetworkItem 网络列表项。
type NetworkItem struct {
	ID      string   `json:"id"`      // 网络 ID
	Name    string   `json:"name"`    // 网络名
	Driver  string   `json:"driver"`  // 网络驱动（bridge/overlay）
	Scope   string   `json:"scope"`   // 网络作用域（local/swarm）
	Subnets []string `json:"subnets"` // IPAM 子网（CIDR，空表示由 Docker 自动分配）
}

// ListNetworks 查询网络列表。
func (s *Service) ListNetworks() ([]NetworkItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	result, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		logger.Error(`查询网络列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]NetworkItem, 0, len(result.Items))
	for _, n := range result.Items {
		items = append(items, NetworkItem{
			ID: n.ID, Name: n.Name, Driver: n.Driver, Scope: n.Scope,
			Subnets: networkSubnetTexts(n.IPAM.Config),
		})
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
	Name       string `json:"name"`       // 卷名
	Driver     string `json:"driver"`     // 卷驱动
	Mountpoint string `json:"mountpoint"` // 宿主机挂载点
}

// ListVolumes 查询卷列表。
func (s *Service) ListVolumes() ([]VolumeItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	result, err := cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		logger.Error(`查询卷列表失败`, zap.Error(err))
		return nil, err
	}
	items := make([]VolumeItem, 0, len(result.Items))
	for _, v := range result.Items {
		items = append(items, VolumeItem{Name: v.Name, Driver: v.Driver, Mountpoint: v.Mountpoint})
	}
	return items, nil
}
