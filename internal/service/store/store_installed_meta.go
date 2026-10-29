// 已安装列表的应用元数据补充：按应用描述填图标 / 分类 / 简介 / 作者与可升级标记，
// 并把老记录缺失的分类副本回填落库（列表的分类 / 作者筛选走 SQL，依赖这几列）。
package service

import (
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// fillInstalledAppMeta 按应用描述补充图标 / 分类 / 简介与可升级标记（查不到时留空）
func (s *StoreService) fillInstalledAppMeta(views []*storedata.InstalledView) {
	apps, err := storeapprepo.New().List(&storedata.AppQueryRequest{})
	if err != nil {
		logger.Warn(`读取商店应用列表失败，已安装列表缺少应用信息`, zap.Error(err))
		return
	}
	// 优先按 仓库键+标识 精确匹配，退而按标识匹配（同标识多仓库时取第一个）
	byRepoIdent := make(map[string]*storedata.App, len(apps))
	byIdent := make(map[string]*storedata.App, len(apps))
	for _, app := range apps {
		byRepoIdent[app.RepoKey+`/`+app.Ident] = app
		if _, exists := byIdent[app.Ident]; !exists {
			byIdent[app.Ident] = app
		}
	}
	for _, view := range views {
		app := byRepoIdent[view.RepoKey+`/`+view.Ident]
		if app == nil {
			app = byIdent[view.Ident]
		}
		if app == nil {
			continue
		}
		view.Icon = app.Icon
		view.Category = app.Category
		view.Type = app.Type
		view.Summary = app.Summary
		view.Author = app.Author
		view.AuthorURL = app.AuthorURL
		view.Publisher = app.Publisher
		view.PublisherURL = app.PublisherURL
		view.Upgradable = StoreVersionNewer(app.Version, view.Version)
		// 落库副本可能是空的（本功能上线前安装的老记录），按需用商店描述补写，
		// 让「分类 / 作者」筛选与关键字搜索也能命中这批数据
		backfillInstalledMeta(view, app)
	}
}

// backfillInstalledMeta 把商店应用的分类 / 简介 / 作者回填到安装记录。
// 只在落库副本有空项时写库（一次生效，之后走正常查询），失败只记日志不影响列表。
func backfillInstalledMeta(view *storedata.InstalledView, app *storedata.App) {
	if view.Category != `` && view.Summary != `` && view.Author != `` {
		return
	}
	if app != nil {
		fillInstalledMeta(view, app.Category, app.Summary, app.Author)
	}
	if err := storeinstalledrepo.New().UpdateAppMeta(view.Id, view.Category, view.Summary, view.Author); err != nil {
		logger.Warn(`回填已安装应用分类信息失败`,
			zap.Uint(`id`, view.Id), zap.String(`ident`, view.Ident), zap.Error(err))
	}
}

// fillInstalledMeta 用应用描述的分类 / 简介 / 作者覆盖安装记录副本（空值不覆盖，
// 避免商店描述缺字段时把已有信息抹成空）。
func fillInstalledMeta(view *storedata.InstalledView, category, summary, author string) {
	if category != `` {
		view.Category = category
	}
	if summary != `` {
		view.Summary = summary
	}
	if author != `` {
		view.Author = author
	}
}
