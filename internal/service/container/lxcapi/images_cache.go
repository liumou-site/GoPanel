// images_cache.go LXC 镜像目录的进程内缓存与启动后台扫描。
//
// 镜像文件数量可能很多，首页统计与镜像页首次打开不应每次都遍历磁盘。程序
// 启动后异步扫描一次，后续 ListImages 直接返回缓存；显式刷新（refresh=1）
// 或镜像拉取 / 导入 / 删除后重新扫描。
package lxcapi

import (
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

var (
	imageCacheMu    sync.RWMutex
	imageCache      []ImageEntry
	imageCacheSig   string
	imageCacheReady bool
	imageScanOnce   sync.Once
)

// imageRootsSignature 把当前参与扫描的目录拼成缓存键；测试或配置切换目录
// 时会自动触发一次重扫，避免返回上一个目录的旧结果。
func imageRootsSignature() string {
	roots := make([]string, 0, 4)
	roots = append(roots, remoteImageRoot())
	for _, root := range localImageRoots() {
		roots = append(roots, root.Path)
	}
	return strings.Join(roots, "\x00")
}

// ListImages 返回缓存中的远程缓存镜像 + 本地镜像；缓存未就绪时同步扫描。
func ListImages() ([]ImageEntry, error) {
	sig := imageRootsSignature()
	imageCacheMu.RLock()
	if imageCacheReady && strings.Compare(imageCacheSig, sig) == 0 {
		items := cloneImageEntries(imageCache)
		imageCacheMu.RUnlock()
		return items, nil
	}
	imageCacheMu.RUnlock()
	return RefreshImages()
}

// RefreshImages 重新扫描镜像目录并原子替换缓存。
func RefreshImages() ([]ImageEntry, error) {
	if err := ensureImageStorage(); err != nil {
		return nil, err
	}
	items, err := scanImages()
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	sig := imageRootsSignature()
	imageCacheMu.Lock()
	imageCache = cloneImageEntries(items)
	imageCacheSig = sig
	imageCacheReady = true
	imageCacheMu.Unlock()
	return cloneImageEntries(items), nil
}

// StartImageScan 程序启动后异步扫描本地镜像并刷新缓存。
//
// 目录初始化同步完成，保证 LXC download 的缓存链接在首个容器创建前就存在；
// 真正的磁盘遍历放在后台，不阻塞面板启动。
func StartImageScan() {
	if err := ensureImageStorage(); err != nil {
		logger.Error(`初始化 LXC 镜像目录失败`, zap.Error(err))
	}
	imageScanOnce.Do(func() {
		go func() {
			start := time.Now()
			items, err := RefreshImages()
			if err != nil {
				logger.Error(`启动扫描 LXC 镜像失败`, zap.Error(err))
				return
			}
			logger.Info(`LXC 镜像启动扫描完成`,
				zap.Int(`count`, len(items)),
				zap.Duration(`elapsed`, time.Since(start)))
		}()
	})
}

func cloneImageEntries(items []ImageEntry) []ImageEntry {
	if len(items) == 0 {
		return []ImageEntry{}
	}
	out := make([]ImageEntry, len(items))
	copy(out, items)
	return out
}
