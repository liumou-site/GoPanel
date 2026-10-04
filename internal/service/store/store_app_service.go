package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeinstalled"
	storereporepo "cnb.cool/liumou.site/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

// StoreAppView 应用视图（应用元数据 + 参数定义 + 是否已安装）。
// 字段的 json 标签与前端 src/api/store.ts 的 StoreAppItem 一一对应。
type StoreAppView struct {
	*storedata.App                     // 应用元数据（json 标签见 storedata.App）
	Options          []StoreOption     `json:"options"`               // 动态参数定义
	Volumes          []StoreMount      `json:"volumes"`               // 卷挂载建议
	Ports            []StorePort       `json:"ports"`                 // 端口暴露建议
	Permissions      *StorePermissions `json:"permissions,omitempty"` // 应用声明的特殊权限（仅存在需确认项时输出，见 StorePermissions.Ptr）
	Installed        bool              `json:"installed"`             // 是否已安装
	SchemaOK         bool              `json:"schema_ok"`             // 描述文件的 schema 是否匹配
	InstallPlan      []string          `json:"install_plan"`          // 安装动作预览（面板原生步骤，无脚本）
	ProjectURL       string            `json:"project_url"`           // 展示用项目地址（repository → homepage → 仓库源地址，见 ProjectURL）
	ProjectAuthor    string            `json:"project_author"`        // 展示用作者 / 团队名称（取 app.toml 的 author）
	ProjectAuthorURL string            `json:"project_author_url"`    // 展示用作者 / 团队主页（认不出时为空串）
	ChannelLabel     string            `json:"channel_label"`         // 缺省版本类型展示名（稳定版 / 测试版 / 开发版）
	ChannelList      []StoreChannel    `json:"channel_list"`          // 可选版本类型（安装时选择）
	ArchList         []string          `json:"arch_list"`             // 支持的 CPU 架构（空表示不限）
	// Databases 数据库关联声明（按组；空表示该应用无需数据库；name 为空时默认取 ident）
	Databases []*StoreDatabase `json:"databases,omitempty"`
	// Upgradable 是否可升级（已安装且商店版本新于已安装版本）
	Upgradable bool `json:"upgradable"`
}

// StoreOverview 商店概览（页面顶部统计）
type StoreOverview struct {
	Repos      int            `json:"repos"`       // 仓库源总数
	Apps       int            `json:"apps"`        // 应用总数
	Installed  int            `json:"installed"`   // 已安装应用数
	Categories map[string]int `json:"categories"`  // 各分类应用数量
	Authors    map[string]int `json:"authors"`     // 各作者 / 团队的应用数量（前端按作者筛选）
	LastSync   uint           `json:"last_sync"`   // 最近一次同步时间（Unix 秒）
	SyncErrors int            `json:"sync_errors"` // 同步出错的仓库数量
	Arch       string         `json:"arch"`        // 面板所在主机架构（前端「仅显示支持本机架构」用）
}

// AppDetail 查询应用详情（含解析后的参数定义与安装状态）
func (s *StoreService) AppDetail(id uint) (*StoreAppView, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, err)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &app.Ident})
	view := s.toViewWithRepo(app, spec, s.repoByKey(app.RepoKey))
	if err != nil && !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	view.Installed = err == nil && installed != nil
	if view.Installed {
		view.Upgradable = StoreVersionNewer(app.Version, installed.Version)
	}
	view.InstallPlan = storeInstallPlan(spec)
	return view, nil
}

// Apps 查询应用列表（支持关键字与分类过滤，附带已安装 / 可升级标记）
func (s *StoreService) Apps(query *storedata.AppQueryRequest) ([]*StoreAppView, error) {
	query.Normalize()
	rows, err := storeapprepo.New().List(query)
	if err != nil {
		return nil, err
	}
	installedIdents, err := storeinstalledrepo.New().ListIdents()
	if err != nil {
		return nil, err
	}
	// 已安装版本映射：用于「可升级」判定（商店版本新于已安装版本）
	installedVersions, err := storeinstalledrepo.New().ListVersionMap()
	if err != nil {
		return nil, err
	}
	// 项目地址需要按仓库源兜底（repository / homepage 都为空时取仓库源地址）
	repoIndex, err := s.repoIndexByKey()
	if err != nil {
		return nil, err
	}
	views := make([]*StoreAppView, 0, len(rows))
	for _, app := range rows {
		if !query.MatchesKeyword(app) {
			continue
		}
		spec, specErr := ParseStoreApp([]byte(app.Spec))
		if specErr != nil {
			logger.Warn(`解析商店应用描述失败`, zap.String(`ident`, app.Ident), zap.Error(specErr))
			continue
		}
		view := s.toViewWithRepo(app, spec, repoIndex[app.RepoKey])
		view.Installed = installedIdents[app.Ident]
		if view.Installed {
			view.Upgradable = StoreVersionNewer(app.Version, installedVersions[app.Ident])
		}
		// 「仅可升级」筛选：已安装且商店版本更新才返回
		if query.Upgradable != nil && *query.Upgradable && !view.Upgradable {
			continue
		}
		views = append(views, view)
	}
	return views, nil
}

// Overview 商店概览统计
func (s *StoreService) Overview() (*StoreOverview, error) {
	repoTotal, err := storereporepo.New().Count(&storedata.RepoQueryRequest{})
	if err != nil {
		return nil, err
	}
	appTotal, err := storeapprepo.New().Count()
	if err != nil {
		return nil, err
	}
	categories, err := storeapprepo.New().ListCategories()
	if err != nil {
		return nil, err
	}
	authors, err := storeapprepo.New().ListAuthors()
	if err != nil {
		return nil, err
	}
	_, installedTotal, err := storeinstalledrepo.New().List(&storedata.InstalledQueryRequest{Page: 1, Size: 20})
	if err != nil {
		return nil, err
	}
	repos, _, err := s.ListRepos(&storedata.RepoQueryRequest{Page: 1, Size: 1000})
	if err != nil {
		return nil, err
	}
	overview := &StoreOverview{
		Repos:      int(repoTotal),
		Apps:       int(appTotal),
		Installed:  int(installedTotal),
		Categories: categories,
		Authors:    authors,
		Arch:       HostArch(),
	}
	for _, repo := range repos {
		if repo.LastSyncAt > overview.LastSync {
			overview.LastSync = repo.LastSyncAt
		}
		if repo.LastSyncError != `` {
			overview.SyncErrors++
		}
	}
	return overview, nil
}

// fetchStoreApp 拉取并解析索引中声明的一个应用
func (s *StoreService) fetchStoreApp(repo *storedata.Repo, raw *StoreRaw, entry StoreEntry) (*StoreAppSpec, error) {
	file := strings.TrimSpace(entry.File)
	if file == `` {
		file = entry.Ident + `.toml`
	}
	appRaw, err := s.fetchStoreFile(repo, file)
	if err != nil {
		return nil, err
	}
	spec, err := ParseStoreApp(appRaw.Data)
	if err != nil {
		return nil, err
	}
	if spec.Ident == `` {
		spec.Ident = entry.Ident
	}
	if spec.Name == `` {
		spec.Name = entry.Name
	}
	// 最后更新时间：描述里声明的 updated 优先，其次描述文件时间、索引文件时间、同步时刻
	spec.UpdatedAt = resolveStoreUpdatedAt(spec, appRaw.ModTime, raw.ModTime, time.Now())
	spec.Raw = appRaw.Data
	return spec, nil
}

// specToModel 把解析后的应用描述转换为持久化模型
func (s *StoreService) specToModel(repo *storedata.Repo, repoKey string, spec *StoreAppSpec, entry StoreEntry) *storedata.App {
	file := strings.TrimSpace(entry.File)
	if file == `` {
		file = entry.Ident + `.toml`
	}
	return &storedata.App{
		RepoKey:     repoKey,
		LastAppURL:  strings.TrimSpace(entry.File),
		Ident:       spec.Ident,
		Name:        spec.Name,
		Version:     spec.Version,
		Category:    spec.Category,
		Icon:        spec.Icon,
		Homepage:    spec.Homepage,
		Repository:  spec.Repository,
		OpenSource:  storeOnOff(spec.OpenSource),
		License:     spec.License,
		Author:      spec.Author,
		AuthorURL:   spec.AuthorURL,
		Summary:     spec.Summary,
		Description: spec.Description,
		Tags:        strings.Join(spec.Tags, `,`),
		Requires:    strings.Join(spec.Requires, `,`),
		UpdatedAt:   spec.UpdatedAt,
		Channel:     DefaultStoreChannel(spec).Name,
		Channels:    wrapStoreList(storeChannelNames(spec.Channels)),
		Arch:        wrapStoreList(spec.Arch),
		Spec:        string(spec.Raw),
		File:        file,
	}
}

// storeOnOff 布尔值转 on/off 存储形态（App.OpenSource 用）
func storeOnOff(v bool) string {
	if v {
		return `on`
	}
	return `off`
}

// AppRepoTags 拉取开源应用的项目 tag 版本列表（实时请求，最新在前；不落库）。
// 仅对声明开源（open_source = on）且附了项目地址的应用生效。
func (s *StoreService) AppRepoTags(id uint) (*StoreRepoTagsResult, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	if app.OpenSource != `on` {
		return nil, fmt.Errorf("%w: 该应用未声明为开源（open_source）", berrors.ErrInvalidInput)
	}
	if strings.TrimSpace(app.Repository) == `` {
		return nil, fmt.Errorf("%w: 该应用未提供项目地址（repository）", berrors.ErrInvalidInput)
	}
	return FetchStoreRepoTags(app.Repository)
}

// toView 组装前端视图
func (s *StoreService) toView(app *storedata.App, spec *StoreAppSpec) *StoreAppView {
	return s.toViewWithRepo(app, spec, nil)
}

// toViewWithRepo 组装前端视图：额外派生「项目地址 / 作者」（依赖应用所属仓库源）
func (s *StoreService) toViewWithRepo(app *storedata.App, spec *StoreAppSpec, repo *storedata.Repo) *StoreAppView {
	return &StoreAppView{
		App:              app,
		ProjectURL:       ProjectURL(app, repo),
		ProjectAuthor:    ProjectAuthor(app),
		ProjectAuthorURL: ProjectAuthorURL(app, repo),
		Options:          spec.Options,
		Volumes:          spec.Volumes,
		Ports:            spec.Ports,
		SchemaOK:         spec.Schema == StoreSpecSchema,
		InstallPlan:      storeInstallPlan(spec),
		ChannelLabel:     DefaultStoreChannel(spec).Label,
		ChannelList:      spec.Channels,
		ArchList:         spec.Arch,
		Databases:        spec.Databases,
		Permissions:      spec.Permissions.Ptr(),
	}
}
