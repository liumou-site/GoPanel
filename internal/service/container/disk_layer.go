// disk_layer.go 本地内容库（分层存储）的真实占用统计。
//
// 为什么需要它（ISSUE #140）：`docker image ls` 的 SIZE 是**该镜像的累计层
// 大小**，含与其他镜像共享的层 —— 而镜像是分层共存于一个本地内容库里的，
// 多个镜像共用同一批层时本地只存一份。删掉一个镜像只回收「只有它引用」的那些
// 层，共享层要等最后一个引用者消失才释放。于是「Σ 镜像大小」不是释放量，
// 它只是「这些镜像叠起来有多高」。
//
// 两个口径都在这里给出，且都由引擎自己报数：
//   - realImageSizes：单个镜像的独占量（Size - SharedSize，引擎按本地引用
//     计数算出来的），回答「删了它现在能回收多少」；
//   - layerSpace：内容库当前占用（`system df` 的 LayersSize），
//     删除前后各取一次，差值就是**实际释放**。
package container

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ImageSize 镜像占用：总量（各层相加，与 `docker images` 的 SIZE 同口径）
// 与独占量（本地只有它引用的层），独占量才是「删掉它就回收」的部分。
type ImageSize struct {
	Total  int64 `json:"total"`  // 累计大小（含共享层）
	Unique int64 `json:"unique"` // 独占大小（删除后立即回收的字节数）
}

// SpaceResult 按类型给出的实际释放；Unknown 表示统计不到
// （此时**不报数字** —— 回退去报镜像累计大小正是本条要修的错）。
type SpaceResult struct {
	Bytes   int64
	Unknown bool
}

// realImageSizes 按镜像 ID（归一化）给出真实占用，统计不到时 ok=false。
// 必须带 SharedSize：引擎默认不算共享量（该字段为 -1），没有它就算不出独占量。
func realImageSizes() (map[string]ImageSize, bool) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, _, err := NewRuntimeClient()
	if err != nil {
		logger.Warn(`连接容器引擎失败，无法统计镜像真实占用`, zap.Error(err))
		return nil, false
	}
	defer func() { _ = cli.Close() }()
	result, err := cli.ImageList(ctx, client.ImageListOptions{SharedSize: true})
	if err != nil {
		logger.Warn(`统计镜像真实占用失败（image ls --shared-size）`, zap.Error(err))
		return nil, false
	}
	out := make(map[string]ImageSize, len(result.Items))
	for i := range result.Items {
		img := &result.Items[i]
		if img.Size < 0 {
			continue
		}
		out[normalizeImageID(img.ID)] = ImageSize{
			Total:  img.Size,
			Unique: uniqueLayerBytes(img),
		}
	}
	return out, true
}

// layerSpace 本地内容库当前占用（字节，ok=false 表示取不到）。
// 层在内容库里只存一份，重复引用不重复计数 —— 它就是「镜像一共占了多少盘」。
func layerSpace() (int64, bool) {
	ctx, cancel := withTimeout(spaceTimeout)
	defer cancel()
	cli, _, err := NewRuntimeClient()
	if err != nil {
		logger.Warn(`连接容器引擎失败，无法统计分层占用`, zap.Error(err))
		return 0, false
	}
	defer func() { _ = cli.Close() }()
	du, err := cli.DiskUsage(ctx, client.DiskUsageOptions{})
	if err != nil {
		logger.Warn(`统计数据根占用失败（system df）`, zap.Error(err))
		return 0, false
	}
	return du.Images.TotalSize, true
}

// uniqueLayerBytes 单个镜像的独占层大小：本地仅它引用的层才算。
// 共享量读不到（-1，引擎没算或平台不支持）时整层按独占计：删掉它时这些层
// 确实会回收，宁可保守说明「按独占算」也不给它记 0。
func uniqueLayerBytes(img *image.Summary) int64 {
	if img.Size < 0 {
		return 0
	}
	if img.SharedSize < 0 {
		return img.Size
	}
	if img.Size <= img.SharedSize {
		return 0
	}
	return img.Size - img.SharedSize
}

// spaceFreed 取删除前后两次内容库占用的差值（只认正数，其余按「不计」：
// 回滚、并发拉取、或引擎口径变化都会让差值不为正，那时不该报一个数）。
func spaceFreed(before, after int64) (int64, bool) {
	freed := before - after
	if freed <= 0 {
		return 0, false
	}
	return freed, true
}

// spaceMeasurable 判断某类清理的释放量能否由本地内容库统计：镜像层与卷在
// 删除那一刻真正回收，容器 / 网络自身不单独占盘（它们的占用由镜像 / 卷承载）。
func spaceMeasurable(kind string) bool {
	return strings.Compare(kind, CleanKindImage) == 0 || strings.Compare(kind, CleanKindVolume) == 0
}

// applyImageRealSizes 用真实占用补齐候选镜像：size_bytes 改为独占大小
// （删掉它就回收的量），size_total_bytes 保留累计大小；统计不到时退回引擎
// 上报的镜像大小，并如实记一条日志（此时数字会高估）。
func applyImageRealSizes(items []CleanImageItem) []CleanImageItem {
	sizes, ok := realImageSizes()
	if !ok {
		logger.Warn(`镜像真实占用统计不可用，候选大小退回镜像累计大小（会高估释放量）`)
		return items
	}
	for i := range items {
		sz, found := sizes[normalizeImageID(items[i].ID)]
		if !found {
			continue
		}
		items[i].SizeBytes = sz.Unique
		items[i].TotalBytes = sz.Total
	}
	return items
}
