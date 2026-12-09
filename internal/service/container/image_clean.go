// image_clean.go 镜像清理：候选查询与批量删除。
package container

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ImageCleanRequest 镜像清理请求（后台任务入参）。
//
// IDs 非空时按 ID 精确删除；IDs 为空时按 Mode 重新查询候选后整体清理
// （前端只关心「清理掉哪些模式」，不必把成千上万条 ID 回传）。
type ImageCleanRequest struct {
	IDs  []string `json:"ids"`  // 待删除镜像 ID 列表（可空，空则按 Mode 全量）
	Mode string   `json:"mode"` // 清理模式：untagged / unused（IDs 为空时生效）
}

// 镜像清理模式。
const (
	ImageCleanUntagged = "untagged" // 未标签：无标签且未被容器使用
	ImageCleanUnused   = "unused"   // 未使用：未被任何容器使用
)

// CleanImageItem 可清理镜像候选。
type CleanImageItem struct {
	ID         string   `json:"id"`               // 镜像 ID
	Tags       []string `json:"tags"`             // 镜像标签列表
	SizeBytes  int64    `json:"size_bytes"`       // 独占大小：删掉它就回收的字节数
	TotalBytes int64    `json:"size_total_bytes"` // 累计层大小（各层相加，含共享层）
	Created    int64    `json:"created"`          // 创建时间戳（秒）
}

// CleanResult 批量清理结果。
type CleanResult struct {
	Deleted int      `json:"deleted"` // 成功删除数
	Failed  int      `json:"failed"`  // 失败数
	Errors  []string `json:"errors"`  // 逐条失败原因
}

// ListCleanImages 按模式返回可清理镜像候选：
//   - untagged：无任何标签（<none>:<none>）且未被容器引用
//   - unused：未被任何容器（含已停止）引用，不限制标签
//
// 候选的 size_bytes 是**独占大小**（删掉它就能回收的部分），不是镜像累计大小：
// 分层存储下多个镜像共用同一批层，按累计大小相加必然高估（ISSUE #140）。
func (s *Service) ListCleanImages(mode string) ([]CleanImageItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	result, err := cli.ImageList(ctx, client.ImageListOptions{All: false})
	if err != nil {
		logger.Error(`查询镜像列表失败`, zap.Error(err))
		return nil, err
	}
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	used := make(map[string]bool, len(containers.Items))
	for _, c := range containers.Items {
		used[normalizeImageID(c.ImageID)] = true
	}
	items := make([]CleanImageItem, 0, len(result.Items))
	for _, img := range result.Items {
		if used[normalizeImageID(img.ID)] {
			continue
		}
		if strings.Compare(mode, ImageCleanUntagged) == 0 && !isUntaggedImage(img.RepoTags) {
			continue
		}
		items = append(items, CleanImageItem{
			ID:         img.ID,
			Tags:       img.RepoTags,
			SizeBytes:  img.Size,
			TotalBytes: img.Size,
			Created:    img.Created,
		})
	}
	// 候选大小换成「真实可回收」：分层存储下共享层不给本镜像记账（ISSUE #140）。
	return applyImageRealSizes(items), nil
}

// isUntaggedImage 判断镜像是否无任何标签（悬空镜像）。
func isUntaggedImage(tags []string) bool {
	if len(tags) == 0 {
		return true
	}
	for _, t := range tags {
		if strings.Compare(t, "<none>:<none>") != 0 {
			return false
		}
	}
	return true
}

// normalizeImageID 归一化镜像/容器 ID：去掉 sha256: 前缀并转小写，
// 便于与容器 ImageID 精确匹配。
func normalizeImageID(id string) string {
	return strings.TrimPrefix(strings.ToLower(id), "sha256:")
}
