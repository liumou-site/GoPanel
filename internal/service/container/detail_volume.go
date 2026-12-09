// detail_volume.go 卷详情读取与「正在使用该卷的容器」装配。
//
// 从 detail.go 拆出：卷详情比网络详情多一层跨资源聚合（用量 + 容器引用），
// 单独成文件便于阅读，也避免 detail.go 继续膨胀。
package container

import (
	"context"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// VolumeUsage 卷用量（来自 system df：仅统计真实用量，不触发额外扫描）。
type VolumeUsage struct {
	RefCount int64 `json:"ref_count"` // 引用该卷的容器数（-1 表示不可用）
	Size     int64 `json:"size"`      // 占用空间（字节，-1 表示驱动不支持）
}

// VolumeDetail 卷详情视图。
type VolumeDetail struct {
	Name       string   `json:"name"`       // 卷名
	Driver     string   `json:"driver"`     // 卷驱动
	Scope      string   `json:"scope"`      // 作用域（local/global）
	Mountpoint string   `json:"mountpoint"` // 宿主机挂载点
	CreatedAt  string   `json:"created_at"` // 创建时间（RFC3339，未提供时为空）
	Labels     []string `json:"labels"`     // 标签（KEY=VALUE）
	Options    []string `json:"options"`    // 驱动选项（KEY=VALUE）
	Status     []string `json:"status"`     // 驱动回报的底层状态（KEY=VALUE）

	Containers []VolumeContainer `json:"containers"` // 正在使用该卷的容器
	RefCount   int64             `json:"ref_count"`  // 引用容器数（未统计时为 -1）
	Size       int64             `json:"size"`       // 占用空间（字节，未统计时为 -1）

	// 归属信息：多引擎列表按行 endpoint 打开详情后，写操作要回到同一引擎。
	Engine   string `json:"engine,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

// VolumeDetail 读取单个卷详情（ref 为卷名）。
//
// 用量（引用数 / 占用空间）在 inspect 结果里**没有**，只能从 `system df` 取；
// 该接口成本较高，因此**失败不阻断详情**：用量失败只让两个数值停在 -1，
// 卷的标识与配置照常返回（列表页点开不能因为一条统计就把整个抽屉打空）。
// 容器清单同理：统计失败只让「正在使用」表为空，不影响其余字段。
func (s *Service) VolumeDetail(ref string) (*VolumeDetail, error) {
	return s.VolumeDetailAt(``, ref)
}

// VolumeDetailAt 读取指定引擎端点上的卷详情。
func (s *Service) VolumeDetailAt(endpoint, ref string) (*VolumeDetail, error) {
	ctx, cancel := withTimeout(queryTimeout)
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
	res, err := cli.VolumeInspect(ctx, ref, client.VolumeInspectOptions{})
	if err != nil {
		logger.Error(`查询卷详情失败`, zap.String(`ref`, ref), zap.Error(err))
		return nil, err
	}
	detail := buildVolumeDetail(&res.Volume)
	if usage, err := cli.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true}); err != nil {
		logger.Warn(`查询卷用量失败（详情照常返回）`, zap.String(`ref`, ref), zap.Error(err))
	} else {
		applyVolumeUsage(detail, usage.Volumes.Items)
	}
	detail.Containers = volumeContainers(ctx, cli, detail)
	detail.Engine = target.Kind
	detail.Owner = target.Owner
	detail.Endpoint = target.Endpoint
	return detail, nil
}

// volumeContainers 装配「正在使用该卷的容器」：容器列表统计不可用时返回空清单。
func volumeContainers(ctx context.Context, cli *client.Client, detail *VolumeDetail) []VolumeContainer {
	idx := loadInfraIndex(ctx, cli)
	return applyVolumeContainers(detail, idx.volumeRefs[detail.Name])
}

// applyVolumeContainers 把引用容器写入详情（空引用归一为空切片，前端不用判 null），
// 并用引用数兜底 system df 缺失的 RefCount。
func applyVolumeContainers(detail *VolumeDetail, refs []VolumeContainer) []VolumeContainer {
	if len(refs) == 0 {
		return []VolumeContainer{}
	}
	if detail.RefCount < 0 {
		detail.RefCount = int64(len(refs))
	}
	return refs
}
