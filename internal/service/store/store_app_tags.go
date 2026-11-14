// store_app_tags.go 安装向导「安装版本」列表的取数入口（按应用 ID 查询）。
//
// 触发条件只看「能否识别出项目地址」：repository 优先，未声明时用描述文件所在
// 仓库主页兜底（自注册方式）——不再要求 open_source，平台上的存量应用因此也能
// 在安装向导里选到上游最新 tag。Git tag 为空时回落 CNB 制品库镜像 tag，都取不到
// 才报错（前端降级为应用注册版本，不阻断安装）。
package service

import (
	"fmt"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
)

// AppRepoTags 拉取应用的平台版本列表（实时请求，最新在前；不落库，60 秒缓存）。
func (s *StoreService) AppRepoTags(id uint) (*StoreRepoTagsResult, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	if StoreIsOfflineApp(app) {
		return nil, fmt.Errorf("%w: 离线导入的应用不走平台版本列表，请按离线包版本安装", berrors.ErrInvalidInput)
	}
	if storeAppRepoURL(app) == `` {
		return nil, fmt.Errorf("%w: 该应用未提供可识别的项目地址（repository / 仓库主页），无法获取平台版本列表", berrors.ErrInvalidInput)
	}
	spec, specErr := ParseStoreApp([]byte(app.Spec))
	if specErr != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, specErr)
	}
	result, err := storeAppVersionTagsCached(app, spec)
	if err != nil {
		// 版本列表是可选项：远端网络 / 令牌不可用时不再让接口 500，
		// 返回空列表与原因，安装向导仍允许用户手填自定义 tag。
		repoURL := storeAppRepoURL(app)
		platform := ``
		if target, parseErr := parseStoreRepoTarget(repoURL); parseErr == nil {
			platform = target.Platform
		}
		return &StoreRepoTagsResult{
			RepoURL:  repoURL,
			Platform: platform,
			Tags:     []StoreRepoTag{},
			Warning:  err.Error(),
		}, nil
	}
	return result, nil
}
