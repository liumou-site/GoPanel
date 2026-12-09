// store_docker_update.go Docker 应用更新检测。
//
// 口径（2026-11-20 用户拍板）：Docker 应用只按镜像仓库的 manifest 摘要判断更新，
// 不再比较商店 tag 版本；tag 版本检测只保留给二进制应用。原因是 Docker 应用的
// 实际内容由镜像摘要决定，同一 tag 被重新推送时版本号不会变化，按 tag 比较会
// 永远认为「已是最新」。
//
// 性能约束（2026-11-20 线上事故）：应用市场 / 已安装列表不能在请求线程里逐个
// 查询远端仓库——几十个已安装应用串行查询会把列表拖到 30 秒，浏览器等超时后
// 页面直接空白。列表只读缓存，缓存未命中时后台刷新，并做同应用并发去重；
// 更新预览是用户明确等待的操作，才允许在有限时间内等待刷新完成。
package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

const (
	// storeDockerUpdateTTL 镜像更新检测缓存时长。
	storeDockerUpdateTTL = 5 * time.Minute
	// storeDockerUpdateCheckTimeout 单个应用一次检测的总超时（同应用镜像并发查询）。
	storeDockerUpdateCheckTimeout = 12 * time.Second
	// storeDockerUpdatePreviewWait 更新预览最多等待一次后台检测的时间。
	storeDockerUpdatePreviewWait = 12 * time.Second
	// storeDockerUpdateAppConcurrency 同时检测的应用数（每个应用内部再并发查镜像）。
	storeDockerUpdateAppConcurrency = 8
)

// storeDockerUpdateStatus 一条 Docker 应用的镜像更新检测结果。
type storeDockerUpdateStatus struct {
	HasUpdate    bool
	ImageRef     string
	LocalDigest  string
	RemoteDigest string
	Warning      string
}

type storeDockerUpdateCacheEntry struct {
	checkedAt  time.Time
	status     storeDockerUpdateStatus
	refreshing bool
	done       chan struct{}
}

var (
	storeDockerUpdateMu    sync.Mutex
	storeDockerUpdateCache = map[string]*storeDockerUpdateCacheEntry{}
	storeDockerUpdateSem   = make(chan struct{}, storeDockerUpdateAppConcurrency)

	// 抽成变量便于单测替换：验证列表查询不被远端探测阻塞。
	storeDockerComposeImages = storeComposeImages
	storeDockerCheckImage    = func(ctx context.Context, ref string) (containersvc.ImageUpdateCheck, error) {
		return containersvc.Svc.CheckImageRefUpdateContext(ctx, ref)
	}
)

// storeDockerAppUpdateStatus 查询 Docker 应用镜像更新状态。
// wait>0 时（更新预览）最多等待 wait 让后台检测完成；列表传 0，只读缓存并触发
// 后台刷新，绝不阻塞请求。
func (s *StoreService) storeDockerAppUpdateStatus(app *storedata.App, installed *storedata.Installed, wait time.Duration) storeDockerUpdateStatus {
	if installed == nil || strings.Compare(strings.TrimSpace(installed.WorkDir), ``) == 0 {
		return storeDockerUpdateStatus{Warning: `安装记录缺少工作目录，无法检测镜像更新`}
	}
	if StoreIsOfflineApp(app) {
		return storeDockerUpdateStatus{Warning: `离线导入的应用不连接镜像仓库，不检测远程更新`}
	}
	key := strings.TrimSpace(installed.Ident)
	storeDockerUpdateMu.Lock()
	entry := storeDockerUpdateCache[key]
	if entry != nil && !entry.refreshing && time.Since(entry.checkedAt) < storeDockerUpdateTTL {
		status := entry.status
		storeDockerUpdateMu.Unlock()
		return status
	}
	if entry != nil && entry.refreshing {
		done, stale := entry.done, entry.status
		storeDockerUpdateMu.Unlock()
		if wait <= 0 {
			return stale
		}
		return waitStoreDockerUpdate(key, done, wait, stale)
	}
	if entry == nil {
		entry = &storeDockerUpdateCacheEntry{}
		storeDockerUpdateCache[key] = entry
	}
	entry.refreshing = true
	entry.done = make(chan struct{})
	done, stale := entry.done, entry.status
	storeDockerUpdateMu.Unlock()

	go s.refreshStoreDockerUpdate(installed, key, done)
	if wait <= 0 {
		return stale
	}
	return waitStoreDockerUpdate(key, done, wait, stale)
}

// waitStoreDockerUpdate 等待后台检测完成；超时返回等待前的旧结果。
func waitStoreDockerUpdate(key string, done <-chan struct{}, wait time.Duration, fallback storeDockerUpdateStatus) storeDockerUpdateStatus {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-done:
		storeDockerUpdateMu.Lock()
		defer storeDockerUpdateMu.Unlock()
		if entry := storeDockerUpdateCache[key]; entry != nil {
			return entry.status
		}
		return fallback
	case <-timer.C:
		return fallback
	}
}

// refreshStoreDockerUpdate 后台执行一次检测并回填缓存。
// 每个应用占一个全局并发位，避免几十个列表请求同时把镜像仓库打满。
func (s *StoreService) refreshStoreDockerUpdate(installed *storedata.Installed, key string, done chan struct{}) {
	storeDockerUpdateSem <- struct{}{}
	defer func() { <-storeDockerUpdateSem }()
	defer close(done)

	ctx, cancel := context.WithTimeout(context.Background(), storeDockerUpdateCheckTimeout)
	defer cancel()
	status := s.checkStoreDockerAppUpdate(ctx, installed)

	storeDockerUpdateMu.Lock()
	if entry := storeDockerUpdateCache[key]; entry != nil {
		entry.status = status
		entry.checkedAt = time.Now()
		entry.refreshing = false
	}
	storeDockerUpdateMu.Unlock()
}

// checkStoreDockerAppUpdate 读取应用编排里的镜像引用，并发与远端摘要对比。
// 任一镜像有更新即判定应用可更新；所有镜像都拿不到仓库摘要时不判定更新。
func (s *StoreService) checkStoreDockerAppUpdate(ctx context.Context, installed *storedata.Installed) storeDockerUpdateStatus {
	workDir := absStorePath(installed.WorkDir)
	images, err := storeDockerComposeImages(workDir)
	if err != nil {
		return storeDockerUpdateStatus{Warning: fmt.Sprintf(`解析应用镜像清单失败：%v`, err)}
	}
	if len(images) == 0 {
		return storeDockerUpdateStatus{Warning: `应用编排未引用任何镜像，无法检测镜像更新`}
	}

	type imageResult struct {
		image string
		check containersvc.ImageUpdateCheck
		err   error
	}
	results := make(chan imageResult, len(images))
	var wg sync.WaitGroup
	imageSem := make(chan struct{}, 4)
	for _, image := range images {
		wg.Add(1)
		go func(image string) {
			defer wg.Done()
			select {
			case imageSem <- struct{}{}:
				defer func() { <-imageSem }()
			case <-ctx.Done():
				results <- imageResult{image: image, err: ctx.Err()}
				return
			}
			check, err := storeDockerCheckImage(ctx, image)
			results <- imageResult{image: image, check: check, err: err}
		}(image)
	}
	wg.Wait()
	close(results)

	var warnings []string
	for result := range results {
		if result.err != nil {
			warnings = append(warnings, fmt.Sprintf(`%s：%v`, result.image, result.err))
			continue
		}
		if result.check.HasUpdate {
			return storeDockerUpdateStatus{
				HasUpdate:    true,
				ImageRef:     result.image,
				LocalDigest:  result.check.LocalDigest,
				RemoteDigest: result.check.RemoteDigest,
			}
		}
		if strings.Compare(result.check.Reason, ``) != 0 {
			warnings = append(warnings, fmt.Sprintf(`%s：%s`, result.image, result.check.Reason))
		}
	}
	status := storeDockerUpdateStatus{}
	if len(warnings) > 0 {
		status.Warning = strings.Join(warnings, `；`)
	}
	return status
}

// clearStoreDockerUpdateCache 更新任务成功后失效该应用的镜像检测缓存，
// 避免刚更新完列表仍显示「可升级」。
func clearStoreDockerUpdateCache(ident string) {
	storeDockerUpdateMu.Lock()
	delete(storeDockerUpdateCache, strings.TrimSpace(ident))
	storeDockerUpdateMu.Unlock()
}
