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
	// 可升级记录需要补平台发布信息：收集后统一并发处理（循环里串行请求会拖慢列表）
	var metaTasks []*storeInstalledUpgradeMetaTask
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
		// 部署类型以安装记录固化的值为准（多类型应用按实际安装形态判断与探测版本），
		// 旧记录为空时用应用描述回填
		if view.Type == `` {
			view.Type = app.Type
		}
		view.Summary = app.Summary
		view.Author = app.Author
		view.AuthorURL = app.AuthorURL
		view.Publisher = app.Publisher
		view.PublisherURL = app.PublisherURL
		view.Website = app.Website
		view.Homepage = app.Homepage
		view.Repository = app.Repository
		// 当前实际版本（二进制探测）+ 可升级判定（Docker 按镜像 / 二进制按 tag）
		if task := s.fillInstalledVersionInfo(view, app); task != nil {
			metaTasks = append(metaTasks, task)
		}
		// 落库副本可能是空的（本功能上线前安装的老记录），按需用商店描述补写，
		// 让「分类 / 作者」筛选与关键字搜索也能命中这批数据
		backfillInstalledMeta(view, app)
	}
	fillInstalledTargetMeta(metaTasks)
}

// backfillInstalledMeta 把商店应用的分类 / 简介 / 作者回填到安装记录。
// 只写非空列：商店描述缺字段时跳过该列，否则等于用空串把老记录的分类 / 作者
// 覆盖掉，这两项筛选从此再也命中不了它。一次生效，之后走正常查询；
// 失败只记日志，不影响列表返回。
func backfillInstalledMeta(view *storedata.InstalledView, app *storedata.App) {
	if app == nil {
		return
	}
	fields := make(map[string]string, 3)
	addInstalledMetaField(fields, `category`, view.Category)
	addInstalledMetaField(fields, `summary`, view.Summary)
	addInstalledMetaField(fields, `author`, view.Author)
	if err := storeinstalledrepo.New().UpdateAppMeta(view.Id, fields); err != nil {
		logger.Warn(`回填已安装应用分类信息失败`,
			zap.Uint(`id`, view.Id), zap.String(`ident`, view.Ident), zap.Error(err))
	}
}

// addInstalledMetaField 只把非空值放进待更新集合（空值不写，避免抹掉已有副本）。
func addInstalledMetaField(fields map[string]string, column, value string) {
	if value != `` {
		fields[column] = value
	}
}
