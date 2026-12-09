// store_network_migrate.go 存量官方应用的默认自定义网络补齐（本地迁移）。
//
// 加默认网络的正路是「同步时改写应用描述」（见 store_network_official.go），
// 但它只对**之后**发生的同步生效：用户从商店拉下来的描述存在本地库里，
// 规范变了不会自己重写。面板升级后要有一次本地改写，否则存量应用要等
// 用户手点「同步仓库」才带上网络——而很多人根本不会点。
//
// 幂等：已带 official 标记的声明会被替换成当前取值，应用自己声明的网络不动。
// 只改本地库、不联网、不落盘应用目录：安装/升级时按最新描述渲染编排。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"

	"go.uber.org/zap"
)

// BackfillOfficialRepoNetwork 为已同步的官方商店应用补写默认自定义网络。
// 在启动时调用（与仓库源预置同一段流程），返回本次改写的应用数量。
func (s *StoreService) BackfillOfficialRepoNetwork() int {
	repoKey := OfficialStoreKey
	rows, err := storeapprepo.New().List(&storedata.AppQueryRequest{RepoKey: &repoKey, Size: 1000})
	if err != nil {
		logger.Warn(`补齐官方应用默认自定义网络失败：读取应用列表出错`, zap.Error(err))
		return 0
	}
	updated := 0
	for _, app := range rows {
		patched := applyOfficialStoreNetwork([]byte(app.Spec), true)
		if strings.Compare(string(patched), app.Spec) == 0 {
			continue
		}
		spec, err := ParseStoreApp(patched)
		if err != nil {
			logger.Warn(`补齐官方应用默认自定义网络失败：改写后的描述无法解析`,
				zap.String(`ident`, app.Ident), zap.Error(err))
			continue
		}
		app.Spec = string(patched)
		app.UpdatedAt = spec.UpdatedAt
		if err := storeapprepo.New().Upsert(app); err != nil {
			logger.Warn(`补齐官方应用默认自定义网络失败：写库出错`,
				zap.String(`ident`, app.Ident), zap.Error(err))
			continue
		}
		updated++
	}
	if updated > 0 {
		logger.Info(`已为官方商店应用补齐默认自定义网络`,
			zap.Int(`apps`, updated), zap.String(`network`, officialStoreNetworkNoteOf()))
	}
	return updated
}
