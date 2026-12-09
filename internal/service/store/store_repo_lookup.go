// store_repo_lookup.go 仓库源按 Key 反查（应用视图派生「项目地址」时兜底用）。
//
// 应用表的 RepoKey 即仓库源唯一 KEY（store_repo.key），与历史数据的
// URL 形态键一并做成 map 避免逐个查库。
package service

import (
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

// repoIndexByKey 返回「仓库源主键 → 仓库源」映射（查询失败不阻断列表，返回空映射）。
// 走仓储层取原始实体（service 出参已视图化，这里需要 IndexURL 等实体方法）。
// 命中键覆盖：唯一 KEY（应用登记用的正式键）+ 仓库地址 + 索引地址 + 本地目录绝对路径
// （后三类兜底命中未迁移的历史数据）。
func (s *StoreService) repoIndexByKey() (map[string]*storedata.Repo, error) {
	list, _, err := storereporepo.New().List(&storedata.RepoQueryRequest{Page: 1, Size: 1000})
	if err != nil {
		return map[string]*storedata.Repo{}, err
	}
	index := make(map[string]*storedata.Repo, len(list))
	for _, repo := range list {
		if strings.Compare(repo.Key, ``) != 0 {
			index[repo.Key] = repo
		}
		index[repo.URL] = repo
		index[repo.IndexURL()] = repo
		if abs, absErr := filepath.Abs(strings.TrimRight(repo.URL, `/`)); absErr == nil {
			index[abs] = repo
		}
	}
	return index, nil
}

// repoByKey 按主键取单个仓库源（查不到返回 nil，不阻断详情）。
// 仓库源数量级很小（个位数），这里直接遍历已启用的仓库源，避免给仓储层多加查询条件。
func (s *StoreService) repoByKey(key string) *storedata.Repo {
	key = strings.TrimSpace(key)
	if strings.Compare(key, ``) == 0 {
		return nil
	}
	index, err := s.repoIndexByKey()
	if err != nil {
		logger.Warn(`查询应用所属仓库源失败`, zap.String(`repo_key`, key), zap.Error(err))
		return nil
	}
	return index[key]
}
