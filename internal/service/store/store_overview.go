// store_overview.go 商店概览统计（自 store_app_service.go 拆出，避免单文件
// 超过行数门禁；与应用列表 / 详情视图分离，便于独立演进）。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"
)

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
		if strings.Compare(spec.Category, ``) == 0 {
			spec.Category = `其他`
		}
		if count := categories[spec.Category]; count <= 1 {
			delete(categories, spec.Category)
		} else {
			categories[spec.Category] = count - 1
		}
		if strings.Compare(spec.Author, ``) != 0 {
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
		if strings.Compare(repo.LastSyncError, ``) != 0 {
			overview.SyncErrors++
		}
	}
	return overview, nil
}
