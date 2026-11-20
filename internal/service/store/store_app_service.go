package service

import (
	"errors"
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

// StoreAppView 应用视图（应用元数据 + 参数定义 + 是否已安装）。
// 字段的 json 标签与前端 src/api/store.ts 的 StoreAppItem 一一对应。
type StoreAppView struct {
	*storedata.App                   // 应用元数据（json 标签见 storedata.App，含 type=主类型）
	Types          []string          `json:"types"`                 // 支持的全部部署类型（docker / binary；多类型应用含两种，安装时可选择）
	Options        []StoreOption     `json:"options"`               // 动态参数定义
	Volumes        []StoreMount      `json:"volumes"`               // 卷挂载建议
	Ports          []StorePort       `json:"ports"`                 // 端口暴露建议
	Networks       []StoreNetwork    `json:"networks"`              // 自定义网络声明（含固定 IP）
	Permissions    *StorePermissions `json:"permissions,omitempty"` // 应用声明的特殊权限（仅存在需确认项时输出，见 StorePermissions.Ptr）
	Binary         *StoreBinary      `json:"binary,omitempty"`      // 二进制应用描述（type = binary 时输出，安装向导据此展示下载/解压/systemd 配置）
	Installed      bool              `json:"installed"`             // 是否已安装
	SchemaOK       bool              `json:"schema_ok"`             // 描述文件的 schema 是否匹配
	InstallPlan    []string          `json:"install_plan"`          // 安装动作预览（面板原生步骤，无脚本）
	ProjectURL     string            `json:"project_url"`           // 展示用项目地址（repository → homepage → 仓库源地址，见 ProjectURL）
	ChannelLabel   string            `json:"channel_label"`         // 缺省版本类型展示名（稳定版 / 测试版 / 开发版）
	// TagsSupported 是否可拉取平台版本列表（项目地址能识别出 GitHub / Gitee / CNB）。
	// 前端「安装版本」区块据此渲染与请求，不再自行用 open_source / project_url 猜测。
	TagsSupported bool `json:"tags_supported"`
	// TagsPlatform 平台标识（github / gitee / cnb；不可拉取时为空串）
	TagsPlatform string `json:"tags_platform"`
	// ImageTagKeys 决定镜像 tag 的独立参数键（历史描述如 DNSGO_TAG）。
	// 安装版本 == 镜像标签：这些参数由安装版本覆盖，前端不再渲染第二个下拉。
	ImageTagKeys []string `json:"image_tag_keys,omitempty"`
	// RepoName 所属仓库备注名（列表卡片「商店名/唯一key」标签用；仓库已删时回退 repo_key）
	RepoName    string         `json:"repo_name"`
	ChannelList []StoreChannel `json:"channel_list"` // 可选版本类型（安装时选择）
	ArchList    []string       `json:"arch_list"`    // 支持的 CPU 架构（空表示不限）
	// Databases 数据库关联声明（按组；空表示该应用无需数据库；name 为空时默认取 ident）
	Databases []*StoreDatabase `json:"databases,omitempty"`
	// AI 平台账户绑定声明（[ai]；存在时安装向导展示账户选择器）
	AI *StoreAI `json:"ai,omitempty"`
	// Upgradable 是否可升级（已安装且商店版本新于已安装版本）
	Upgradable bool `json:"upgradable"`
	// InstallCount 应用安装次数（来自统计端；未接统计端或查询失败时恒为 0）
	InstallCount int64 `json:"install_count"`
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
		view.Upgradable = s.storeUpgradeInfoFor(storeUpgradeInfoParams{App: app, Spec: spec, Installed: installed, CurrentVersion: installed.Version}).Upgradable
	}
	view.InstallPlan = storeInstallPlan(spec)
	return view, nil
}

// AppsPage 应用列表分页结果（列表 + 过滤后的总数，供前端分页组件使用）
type AppsPage struct {
	Rows  []*StoreAppView // 当前页应用
	Total int             // 过滤后的应用总数
}

// Apps 查询应用列表（支持关键字与分类过滤，附带已安装 / 可升级标记）。
// 返回当前页数据与过滤后的总数：关键字 / 可升级筛选在内存中完成，
// 必须先过滤再分页（否则页大小会被筛掉的行吃掉，页码与总数都会失真）。
func (s *StoreService) Apps(query *storedata.AppQueryRequest) (*AppsPage, error) {
	query.Normalize()
	rows, err := storeapprepo.New().List(query)
	if err != nil {
		return nil, err
	}
	// 已安装记录：用于「已安装 / 可升级」标记。Docker 应用判定需要工作目录
	// （解析编排镜像），因此一次取回完整记录，而不是只拿标识与版本映射。
	installedRows, _, err := storeinstalledrepo.New().List(&storedata.InstalledQueryRequest{
		Page: 1, Size: installedScanLimit(),
	})
	if err != nil {
		return nil, err
	}
	installedByIdent := make(map[string]*storedata.Installed, len(installedRows))
	for _, record := range installedRows {
		if _, exists := installedByIdent[record.Ident]; !exists {
			installedByIdent[record.Ident] = record
		}
	}
	// 项目地址需要按仓库源兜底（repository / homepage 都为空时取仓库源地址）
	repoIndex, err := s.repoIndexByKey()
	if err != nil {
		return nil, err
	}
	views := make([]*StoreAppView, 0, len(rows))
	for _, app := range rows {
		// 离线导入的应用不出现在应用市场（有独立「离线安装」标签页展示与安装）
		if app.RepoKey == StoreOfflineRepoKey {
			continue
		}
		if !query.MatchesKeyword(app) {
			continue
		}
		spec, specErr := ParseStoreApp([]byte(app.Spec))
		if specErr != nil {
			logger.Warn(`解析商店应用描述失败`, zap.String(`ident`, app.Ident), zap.Error(specErr))
			continue
		}
		// 类型筛选按 spec 声明的全量类型匹配：多类型应用（如 docker+binary）
		// 在任意一种类型筛选下都应命中，而非只看主类型
		if query.Type != nil && strings.TrimSpace(*query.Type) != `` && !spec.HasType(strings.TrimSpace(*query.Type)) {
			continue
		}
		view := s.toViewWithRepo(app, spec, repoIndex[app.RepoKey])
		record := installedByIdent[app.Ident]
		if record != nil {
			view.Installed = true
			// Docker 按镜像摘要、二进制按版本 tag，统一走 storeUpgradeInfoFor
			view.Upgradable = s.storeUpgradeInfoFor(storeUpgradeInfoParams{App: app, Spec: spec, Installed: record, CurrentVersion: record.Version}).Upgradable
		}
		// 「仅可升级」筛选：已安装且商店版本更新才返回
		if query.Upgradable != nil && *query.Upgradable && !view.Upgradable {
			continue
		}
		views = append(views, view)
	}
	// 安装次数：随列表一次取回（按本页涉及的标识批量查，避免逐卡片请求统计端），
	// 既是卡片上的「N 次安装」，也是"sort=installs" 的排序依据
	installCounts := s.appInstallCounts(viewIdents(views))
	fillViewInstalls(views, installCounts)
	// 排序在**过滤之后、分页之前**做：先截页再排会把排序范围局限在本页内。
	// updated 与 installs 互斥，switch 单点分流（新增排序方式只改这里一处）。
	switch sortMode(query.Sort) {
	case storedata.StoreSortInstalls:
		sortViewsByInstalls(views, installCounts)
	case storedata.StoreSortUpdated:
		sortViewsByUpdated(views)
	}
	total := len(views)
	return &AppsPage{Rows: pageSlice(views, query.Page, query.Size), Total: total}, nil
}

// sortMode 规范化前端传来的排序方式（大小写与空白不敏感，空串 = 默认按名称）。
func sortMode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// pageSlice 按页码截取切片（page 从 1 起，越界返回空切片）。
func pageSlice(views []*StoreAppView, page, size int) []*StoreAppView {
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = storedata.DefaultAppPageSize
	}
	start := (page - 1) * size
	if start >= len(views) {
		return []*StoreAppView{}
	}
	end := start + size
	if end > len(views) {
		end = len(views)
	}
	return views[start:end]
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
	// 离线导入的应用不计入商店概览（分类 / 作者统计同样扣除，避免干扰市场筛选）
	offlineSpecs, err := s.offlineOverviewSpecs()
	if err != nil {
		return nil, err
	}
	appTotal -= int64(len(offlineSpecs))
	for _, spec := range offlineSpecs {
		if spec.Category == `` {
			spec.Category = `其他`
		}
		if count := categories[spec.Category]; count <= 1 {
			delete(categories, spec.Category)
		} else {
			categories[spec.Category] = count - 1
		}
		if spec.Author != `` {
			if count := authors[spec.Author]; count <= 1 {
				delete(authors, spec.Author)
			} else {
				authors[spec.Author] = count - 1
			}
		}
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

// toViewWithRepo 组装前端视图：额外派生「项目地址 / 作者」（依赖应用所属仓库源）
func (s *StoreService) toViewWithRepo(app *storedata.App, spec *StoreAppSpec, repo *storedata.Repo) *StoreAppView {
	repoName := ``
	if repo != nil {
		repoName = repo.Name
	}
	tagsSupported, tagsPlatform := storeAppTagsSupported(app)
	return &StoreAppView{
		App:           app,
		RepoName:      repoName,
		Types:         spec.Types,
		ProjectURL:    ProjectURL(app, repo),
		TagsSupported: tagsSupported,
		TagsPlatform:  tagsPlatform,
		ImageTagKeys:  storeImageTagOptionKeys(spec),
		Options:       spec.Options,
		Volumes:       spec.Volumes,
		Ports:         spec.Ports,
		Networks:      spec.Networks,
		Binary:        spec.Binary,
		SchemaOK:      spec.Schema == StoreSpecSchema,
		InstallPlan:   storeInstallPlan(spec),
		ChannelLabel:  DefaultStoreChannel(spec).Label,
		ChannelList:   spec.Channels,
		ArchList:      spec.Arch,
		Databases:     spec.Databases,
		AI:            spec.AI,
		Permissions:   spec.Permissions.Ptr(),
	}
}
