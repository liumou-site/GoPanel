// image_clean.go 镜像清理：候选查询与批量删除。
package docker

import (
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 镜像清理模式。
const (
	ImageCleanUntagged = "untagged" // 未标签：无标签且未被容器使用
	ImageCleanUnused   = "unused"   // 未使用：未被任何容器使用
)

// CleanImageItem 可清理镜像候选。
type CleanImageItem struct {
	ID        string   `json:"id"`         // 镜像 ID
	Tags      []string `json:"tags"`       // 镜像标签列表
	SizeBytes int64    `json:"size_bytes"` // 镜像大小（字节）
	Created   int64    `json:"created"`    // 创建时间戳（秒）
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
func (s *Service) ListCleanImages(mode string) ([]CleanImageItem, error) {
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
		if mode == ImageCleanUntagged && !isUntaggedImage(img.RepoTags) {
			continue
		}
		items = append(items, CleanImageItem{
			ID:        img.ID,
			Tags:      img.RepoTags,
			SizeBytes: img.Size,
			Created:   img.Created,
		})
	}
	return items, nil
}

// CleanImages 按 ID 批量删除镜像，逐条记录成功与失败。
func (s *Service) CleanImages(ids []string) (CleanResult, error) {
	res := CleanResult{}
	for _, id := range ids {
		if err := s.RemoveImage(id); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, id+": "+err.Error())
			continue
		}
		res.Deleted++
	}
	return res, nil
}

// isUntaggedImage 判断镜像是否无任何标签（悬空镜像）。
func isUntaggedImage(tags []string) bool {
	if len(tags) == 0 {
		return true
	}
	for _, t := range tags {
		if t != "<none>:<none>" {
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
