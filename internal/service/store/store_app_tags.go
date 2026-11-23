// store_app_tags.go 安装向导「安装版本」列表的取数入口（按应用 ID 查询）。
//
// 取数口径按部署类型分流（与 storeAppVersionTags 一致）：
//   - Docker 应用只认镜像标签：无需可识别的项目地址，镜像声明到哪个仓库
//     （CNB 制品库 / Docker Hub / 其它标准镜像源）就到那里查 tag；
//   - 二进制应用按项目 Git tag：repository 优先，未声明时用描述文件所在
//     仓库主页兜底（自注册方式）——不再要求 open_source，平台上的存量应用
//     因此也能在安装向导里选到上游最新 tag；
//   - 都取不到才降级（空列表 + warning，前端回退应用注册版本，不阻断安装）。
package service

import (
	"fmt"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
)

// AppRepoTags 拉取应用的平台版本列表（实时请求，最新在前；不落库，60 秒缓存）。
// force=true 跳过缓存重新取数：镜像源切换后手动刷新、或上一次因瞬时网络异常
// 拿到失败缓存时使用（失败结果同样缓存 60 秒，不强制刷新无法自愈）。
func (s *StoreService) AppRepoTags(id uint, force bool) (*StoreRepoTagsResult, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	if StoreIsOfflineApp(app) {
		return nil, fmt.Errorf("%w: 离线导入的应用不走平台版本列表，请按离线包版本安装", berrors.ErrInvalidInput)
	}
	spec, specErr := ParseStoreApp([]byte(app.Spec))
	if specErr != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, specErr)
	}
	installType := storeAppVersionType(app, spec, ``)
	// 只有二进制应用依赖项目地址；Docker 应用按镜像标签取数，与仓库地址无关
	if installType != StoreTypeDocker && storeAppRepoURL(app) == `` {
		return nil, fmt.Errorf("%w: 该应用未提供可识别的项目地址（repository / 仓库主页），无法获取平台版本列表", berrors.ErrInvalidInput)
	}
	if force {
		clearStoreAppTagCache(app, installType)
	}
	result, err := storeAppVersionTagsCached(app, spec, installType)
	if err != nil {
		// 版本列表是可选项：远端网络 / 令牌不可用时不再让接口 500，
		// 返回空列表与原因，安装向导仍允许用户手填自定义 tag。
		_, platform := storeAppTagsSupported(app)
		return &StoreRepoTagsResult{
			RepoURL:  storeAppRepoURL(app),
			Platform: platform,
			Tags:     []StoreRepoTag{},
			Warning:  err.Error(),
		}, nil
	}
	return result, nil
}
