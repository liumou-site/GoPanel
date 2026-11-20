// store_docker_update.go Docker 应用更新检测。
//
// 口径（2026-11-20 用户拍板）：Docker 应用只按镜像仓库的 manifest 摘要判断更新，
// 不再比较商店 tag 版本；tag 版本检测只保留给二进制应用。原因是 Docker 应用的
// 实际内容由镜像摘要决定，同一 tag 被重新推送时版本号不会变化，按 tag 比较会
// 永远认为「已是最新」。
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/docker"
)

// storeDockerUpdateTTL Docker 镜像更新检测缓存。列表与预览会反复询问同一条
// 安装记录，远端 distribution 查询不能每次都打；拉取成功后主动失效。
const storeDockerUpdateTTL = 2 * time.Minute

// storeDockerUpdateStatus 一条 Docker 应用的镜像更新检测结果。
type storeDockerUpdateStatus struct {
	HasUpdate    bool
	ImageRef     string
	LocalDigest  string
	RemoteDigest string
	Warning      string
}

type storeDockerUpdateCacheEntry struct {
	checkedAt time.Time
	status    storeDockerUpdateStatus
}

var (
	storeDockerUpdateMu    sync.Mutex
	storeDockerUpdateCache = map[string]storeDockerUpdateCacheEntry{}
)

// storeDockerAppUpdateStatus 检测 Docker 应用是否有镜像更新（带进程内缓存）。
// installed 为空或无工作目录时返回「无法检测」。
func (s *StoreService) storeDockerAppUpdateStatus(app *storedata.App, installed *storedata.Installed) storeDockerUpdateStatus {
	if installed == nil || strings.TrimSpace(installed.WorkDir) == `` {
		return storeDockerUpdateStatus{Warning: `安装记录缺少工作目录，无法检测镜像更新`}
	}
	if StoreIsOfflineApp(app) {
		return storeDockerUpdateStatus{Warning: `离线导入的应用不连接镜像仓库，不检测远程更新`}
	}
	key := strings.TrimSpace(installed.Ident)
	storeDockerUpdateMu.Lock()
	if entry, ok := storeDockerUpdateCache[key]; ok && time.Since(entry.checkedAt) < storeDockerUpdateTTL {
		storeDockerUpdateMu.Unlock()
		return entry.status
	}
	storeDockerUpdateMu.Unlock()

	status := s.checkStoreDockerAppUpdate(installed)
	storeDockerUpdateMu.Lock()
	storeDockerUpdateCache[key] = storeDockerUpdateCacheEntry{checkedAt: time.Now(), status: status}
	storeDockerUpdateMu.Unlock()
	return status
}

// checkStoreDockerAppUpdate 读取应用编排里的镜像引用，逐个与远端摘要对比。
// 任一镜像有更新即判定应用可更新；所有镜像都拿不到仓库摘要时不判定更新。
func (s *StoreService) checkStoreDockerAppUpdate(installed *storedata.Installed) storeDockerUpdateStatus {
	workDir := absStorePath(installed.WorkDir)
	images, err := storeComposeImages(workDir)
	if err != nil {
		return storeDockerUpdateStatus{Warning: fmt.Sprintf(`解析应用镜像清单失败：%v`, err)}
	}
	if len(images) == 0 {
		return storeDockerUpdateStatus{Warning: `应用编排未引用任何镜像，无法检测镜像更新`}
	}
	var warnings []string
	for _, image := range images {
		check, err := dockersvc.Svc.CheckImageRefUpdate(image)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf(`%s：%v`, image, err))
			continue
		}
		if check.HasUpdate {
			return storeDockerUpdateStatus{
				HasUpdate:    true,
				ImageRef:     image,
				LocalDigest:  check.LocalDigest,
				RemoteDigest: check.RemoteDigest,
			}
		}
		if check.Reason != `` {
			warnings = append(warnings, fmt.Sprintf(`%s：%s`, image, check.Reason))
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
