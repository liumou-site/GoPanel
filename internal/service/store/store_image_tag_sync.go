// store_image_tag_sync.go 同步阶段持久化「实际版本 tag」。
//
// 应用商店同步时，把应用「当前实际可安装的最新版本」落库到 store_app.image_tag
// 供列表/卡片展示（安装版本 == 镜像标签，安装时该版本即镜像 tag）：
//   - Docker 应用：查询镜像仓库 tag 列表（CNB 制品库走 OpenAPI，其余镜像源走
//     标准 Registry v2），写入最新 tag（列表首位，newest first）——镜像被清理
//     但仓库 Git tag 还在的版本不能再出现在卡片上；
//   - 二进制应用：项目地址能识别出 GitHub / Gitee / CNB 平台时，拉取项目
//     Git tag，写入最新的**版本形** tag（dev / latest 等滚动标签不算版本，
//     避免「镜像 dev」这类无意义展示）；
//   - 查询失败（无令牌 / 网络错误 / 仓库无 tag）：清空 image_tag，
//     展示层回退到应用注册的 version——不拿可能已过期的旧值误导用户。
//
// 查询走 storeAppVersionTagsCached 的 60 秒进程内缓存，安装预览与安装任务
// 复用同一次远端请求；失败只记日志，不阻断同步。
package service

import (
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"

	"go.uber.org/zap"
)

// refreshStoreImageTag 同步单个应用时刷新实际版本 tag（失败清空并记日志，不阻断同步）。
// Docker 应用以镜像仓库实际 tag 为准；二进制应用以项目平台 Git tag 为准，
// 项目地址识别不出平台的仍不做处理，展示回退注册版本。
func (s *StoreService) refreshStoreImageTag(repoKey string, spec *StoreAppSpec) {
	if spec == nil || spec.Ident == `` {
		return
	}
	installType := storeAppVersionType(nil, spec, ``)
	app := &storedata.App{
		RepoKey:    repoKey,
		Ident:      spec.Ident,
		Repository: spec.Repository,
		Homepage:   spec.Homepage,
	}
	if installType != StoreTypeDocker && storeAppRepoURL(app) == `` {
		return // 项目地址识别不出平台：无从拉取，维持注册版本
	}
	tag := ``
	if result, err := storeVersionTagFetcher(app, spec, installType); err == nil && result != nil && len(result.Tags) > 0 {
		if installType == StoreTypeDocker {
			tag = result.Tags[0].Name
		} else if result.Source == storeTagSourceGit {
			tag = firstStoreVersionTagName(result.Tags)
		}
	}
	if err := storeapprepo.New().UpdateImageTag(repoKey, spec.Ident, tag); err != nil {
		logger.Warn(`写入商店应用实际镜像 tag 失败`,
			zap.String(`repo`, repoKey), zap.String(`ident`, spec.Ident), zap.Error(err))
	}
}

// firstStoreVersionTagName 取列表中第一个版本形 tag（sortStoreTags 保证版本形
// 排在最前，此处仍按匹配扫描，防御未排序输入）；没有版本形 tag 返回空串。
func firstStoreVersionTagName(tags []StoreRepoTag) string {
	for _, tag := range tags {
		if isStoreVersionTag(tag.Name) {
			return tag.Name
		}
	}
	return ``
}
