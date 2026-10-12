// store_repo_seed.go 中心商店仓库源预置。
//
// 面板首次启动（建表完成后）自动写入官方仓库源，用户无需在
// 「设置 → 应用商店 → 仓库源」中手动填写地址即可看到内置应用。
//
//   - 写库与联网分离：EnsureOfficialRepo 只做本地落库与标记写入，
//     SyncRepoAsync 负责后台拉取内容，无外网环境不阻塞启动；
//   - 仅预置一次：以 nging_kv 标记守卫，用户删除该仓库源后不再自动重建。
package service

import (
	kvdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/kv"
	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	kvrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"
	storereporepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

// 中心商店预置常量
const (
	// OfficialStoreURL 官方商店仓库地址（独立的商店仓库，拉取时按分支换算为原始内容地址）
	OfficialStoreURL = `https://cnb.cool/liumou_site/Panel/PanelStore`
	// OfficialStoreBranch 官方商店仓库分支
	OfficialStoreBranch = `master`
	// OfficialStoreName 中心商店展示名称（同时作为重复预置的判断依据）
	OfficialStoreName = `GoPanel 中心商店`
	// officialSeededKVKey 预置标记键：存在即表示已预置过
	officialSeededKVKey = `store.official_repo_seeded`
	// storeSeedKVType 预置标记所属的 KV 类型
	storeSeedKVType = `store`
)

// EnsureOfficialRepo 幂等预置中心商店仓库源。
// 返回本次新建的仓库源；已预置过、同名仓库源已存在或写库失败时返回 nil。
func (s *StoreService) EnsureOfficialRepo() *storedata.Repo {
	if officialRepoSeeded() {
		return nil
	}
	repo, err := createOfficialRepo()
	if err != nil {
		logger.Warn(`预置中心商店仓库源失败`, zap.String(`url`, OfficialStoreURL), zap.Error(err))
		return nil
	}
	if err := markOfficialRepoSeeded(); err != nil {
		logger.Warn(`写入中心商店预置标记失败`, zap.Error(err))
	}
	if repo == nil {
		return nil
	}
	logger.Info(`已预置中心商店仓库源`,
		zap.Uint(`id`, repo.Id),
		zap.String(`name`, repo.Name),
		zap.String(`url`, repo.URL),
	)
	return repo
}

// SyncRepoAsync 后台静默同步仓库源（服务启动流程调用）。
// 复用仓库同步的 panic 保护与错误落库逻辑，失败不阻断启动。
func (s *StoreService) SyncRepoAsync(repo *storedata.Repo) {
	if repo == nil {
		return
	}
	s.syncRepoQuietly(repo)
}

// officialRepoSeeded 判断中心商店是否已预置过（标记读取失败按未预置处理，
// 后续同名仓库源的唯一性校验仍可兜住重复写入）
func officialRepoSeeded() bool {
	row, err := kvrepo.New().GetByKeyOptional(storeSeedKVType, officialSeededKVKey)
	if err != nil {
		logger.Warn(`读取中心商店预置标记失败`, zap.Error(err))
		return false
	}
	return row != nil
}

// createOfficialRepo 写入中心商店仓库源；同名仓库源已存在时返回 (nil, nil)
func createOfficialRepo() (*storedata.Repo, error) {
	name := OfficialStoreName
	exists, err := storereporepo.New().Count(&storedata.RepoQueryRequest{Name: &name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		logger.Info(`同名商店仓库源已存在，跳过中心商店预置`, zap.String(`name`, name))
		return nil, nil
	}
	repo := &storedata.Repo{
		Key:         `official`,
		Name:        OfficialStoreName,
		URL:         OfficialStoreURL,
		Branch:      OfficialStoreBranch,
		Description: `GoPanel 官方商店（独立仓库），内置 DBX / MySQL / Redis / PostgreSQL 等常用应用`,
		Official:    `1`,
		Enabled:     `1`,
		Priority:    0,
	}
	repo.ApplyDefaults()
	if err := storereporepo.New().Create(repo); err != nil {
		return nil, err
	}
	return repo, nil
}

// markOfficialRepoSeeded 写入预置标记（失败仅告警：下次启动会被同名仓库源校验兜住）
func markOfficialRepoSeeded() error {
	return kvrepo.New().Create(&kvdata.KV{
		Key:          officialSeededKVKey,
		Type:         storeSeedKVType,
		Value:        `1`,
		ChildKeyType: `number`,
		Description:  `中心商店仓库源预置标记（首次启动写入，删除后不再自动重建）`,
	})
}
