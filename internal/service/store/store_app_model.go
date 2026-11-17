// store_app_model.go 商店应用「描述 → 持久化模型」的转换。
//
// 从 store_app_service.go 拆出（该文件已越过 250 行告警线）：这里只负责
// 拉取/解析后的 StoreAppSpec 与落库模型 storedata.App 之间的映射，
// 与 store_app_service.go 的「视图组装 / 查询」职责相互独立。
package service

import (
	"context"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// fetchStoreApp 拉取并解析索引中声明的一个应用（兼容入口，不施加源级超时）。
func (s *StoreService) fetchStoreApp(repo *storedata.Repo, raw *StoreRaw, entry StoreEntry) (*StoreAppSpec, error) {
	return s.fetchStoreAppContext(context.Background(), repo, raw, entry)
}

// fetchStoreAppContext 在给定上下文内拉取并解析索引中声明的一个应用。
func (s *StoreService) fetchStoreAppContext(ctx context.Context, repo *storedata.Repo, raw *StoreRaw, entry StoreEntry) (*StoreAppSpec, error) {
	file := strings.TrimSpace(entry.File)
	if file == `` {
		file = entry.Ident + `.toml`
	}
	appRaw, err := s.fetchStoreFileContext(ctx, repo, file)
	if err != nil {
		return nil, err
	}
	// 官方商店的应用描述由面板补写默认自定义网络（应用作者自己声明了网络时
	// 原样保留），随同步落到本地库；此后安装走的是同一份描述，没有特殊分支。
	appRaw.Data = applyOfficialStoreNetwork(appRaw.Data, isOfficialStoreRepo(repo))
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
func (s *StoreService) specToModel(repoKey string, spec *StoreAppSpec, entry StoreEntry) *storedata.App {
	file := strings.TrimSpace(entry.File)
	if file == `` {
		file = entry.Ident + `.toml`
	}
	return &storedata.App{
		RepoKey:      repoKey,
		LastAppURL:   strings.TrimSpace(entry.File),
		Ident:        spec.Ident,
		Name:         spec.Name,
		Version:      spec.Version,
		Category:     spec.Category,
		Type:         spec.Type,
		Icon:         spec.Icon,
		Website:      spec.Website,
		Homepage:     spec.Homepage,
		Repository:   spec.Repository,
		OpenSource:   storeOnOff(spec.OpenSource),
		License:      spec.License,
		Author:       spec.Author,
		AuthorURL:    spec.AuthorURL,
		Publisher:    spec.Publisher,
		PublisherURL: spec.PublisherURL,
		Summary:      spec.Summary,
		Description:  spec.Description,
		Tags:         strings.Join(spec.Tags, `,`),
		Requires:     strings.Join(spec.Requires, `,`),
		UpdatedAt:    spec.UpdatedAt,
		Channel:      DefaultStoreChannel(spec).Name,
		Channels:     wrapStoreList(storeChannelNames(spec.Channels)),
		Arch:         wrapStoreList(spec.Arch),
		Spec:         string(spec.Raw),
		File:         file,
	}
}

// storeOnOff 布尔值转 on/off 存储形态（App.OpenSource 用）
func storeOnOff(v bool) string {
	if v {
		return `on`
	}
	return `off`
}
