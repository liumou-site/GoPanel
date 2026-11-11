// store_image_tag_sync.go 同步阶段持久化「实际镜像版本」。
//
// 应用商店同步时，对镜像托管在 CNB 制品库的应用查询制品库 tag 列表，
// 把最新的实际镜像 tag 落库到 store_app.image_tag 供列表/卡片展示：
//   - 查询成功：写入最新 tag（列表首位，newest first）；
//   - 查询失败（无令牌 / 网络错误 / 制品库无 tag）：清空 image_tag，
//     展示层回退到应用注册的 version——不拿可能已被清理的旧值误导用户；
//   - 非制品库镜像（Docker Hub / GitHub 等）：无对应的镜像平台查询接口，
//     不做处理，展示同样回退注册版本。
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

// refreshStoreImageTag 同步单个应用时刷新实际镜像 tag（失败清空并记日志，不阻断同步）。
func (s *StoreService) refreshStoreImageTag(repoKey string, spec *StoreAppSpec) {
	if spec == nil || spec.Ident == `` || !storeSpecHasCNBRegistryImage(spec) {
		return
	}
	app := &storedata.App{RepoKey: repoKey, Ident: spec.Ident}
	tag := ``
	if result, err := storeVersionTagFetcher(app, spec); err == nil && result != nil &&
		result.Source == storeTagSourceRegistry && len(result.Tags) > 0 {
		tag = result.Tags[0].Name
	}
	if err := storeapprepo.New().UpdateImageTag(repoKey, spec.Ident, tag); err != nil {
		logger.Warn(`写入商店应用实际镜像 tag 失败`,
			zap.String(`repo`, repoKey), zap.String(`ident`, spec.Ident), zap.Error(err))
	}
}
