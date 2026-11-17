package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// StoreService 应用商店业务逻辑（仓库源管理 + 内容同步 + 应用安装）
type StoreService struct{}

// StoreSvc 单例
var StoreSvc = &StoreService{}

// ---- 仓库源管理 ----

// ListRepos 分页查询仓库源（出参为视图，不暴露实体内部字段；应用数量为实时统计）
func (s *StoreService) ListRepos(query *storedata.RepoQueryRequest) ([]*storedata.RepoView, int64, error) {
	query.Normalize()
	rows, total, err := storereporepo.New().List(query)
	if err != nil {
		return nil, 0, err
	}
	views := storedata.NewRepoViews(rows)
	s.fillRepoAppCounts(views)
	return views, total, nil
}

// fillRepoAppCounts 以 store_app 实时统计覆盖同步快照：
// 仓库 KEY 改名清理应用、同步失败期间的应用增删都会让快照漂移。
// 统计失败时保留快照兜底（仅记日志，不影响列表）。
func (s *StoreService) fillRepoAppCounts(views []*storedata.RepoView) {
	keys := make([]string, 0, len(views))
	for _, v := range views {
		keys = append(keys, v.Key)
	}
	counts, err := storeapprepo.New().CountByRepoKeys(keys)
	if err != nil {
		logger.Warn(`统计仓库应用数量失败，列表回退同步快照`, zap.Error(err))
		return
	}
	for _, v := range views {
		v.AppCount = util.ToUint(counts[v.Key])
	}
}

// CreateRepo 新增仓库源并立即同步其内容
func (s *StoreService) CreateRepo(in *storedata.RepoInput) error {
	if strings.TrimSpace(in.URL) == `` {
		return fmt.Errorf("%w: 仓库地址不能为空", berrors.ErrInvalidInput)
	}
	m := repoFromInput(in, nil)
	m.ApplyDefaults()
	if m.Official == `` {
		m.Official = `0`
	}
	// 唯一 KEY：应用登记与安装目录的依据。索引（index.toml）声明的 key 优先
	//（同步时只读采用）；创建时先按地址自动生成兜底，保证首次同步前目录可用
	if err := s.generateRepoKeyInto(m); err != nil {
		return err
	}
	exists, err := storereporepo.New().Count(&storedata.RepoQueryRequest{Name: &m.Name})
	if err != nil {
		return err
	}
	if exists > 0 {
		return berrors.ErrConflict
	}
	if err := storereporepo.New().Create(m); err != nil {
		logger.Error(`新增商店仓库源失败`, zap.String(`url`, m.URL), zap.Error(err))
		return err
	}
	logger.Info(`新增商店仓库源成功`,
		zap.Uint(`id`, m.Id), zap.String(`name`, m.Name), zap.String(`key`, m.Key), zap.String(`url`, m.URL))
	s.syncRepoQuietly(m)
	return nil
}

// UpdateRepo 编辑仓库源
func (s *StoreService) UpdateRepo(id uint, in *storedata.RepoInput) error {
	current, err := storereporepo.New().GetBy(&storedata.RepoQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	if strings.TrimSpace(in.URL) == `` {
		return berrors.ErrInvalidInput
	}
	m := repoFromInput(in, current)
	m.ApplyDefaults()
	return storereporepo.New().Update(m)
}

// repoFromInput 由入参构建仓库源实体；current 非空时保留不可改字段
// （创建时间/官方标记/同步状态/唯一 KEY——KEY 创建后不可改，保证安装目录稳定）。
func repoFromInput(in *storedata.RepoInput, current *storedata.Repo) *storedata.Repo {
	m := &storedata.Repo{
		Name:        strings.TrimSpace(in.Name),
		URL:         strings.TrimSpace(in.URL),
		Branch:      in.Branch,
		Description: in.Description,
		Enabled:     in.Enabled,
		Priority:    in.Priority,
	}
	if current != nil {
		m.Id = current.Id
		m.Key = current.Key
		m.Created = current.Created
		m.Official = current.Official
		m.LastSyncAt = current.LastSyncAt
	}
	return m
}

// DeleteRepo 删除仓库源及其应用缓存
func (s *StoreService) DeleteRepo(id uint) error {
	current, err := storereporepo.New().GetBy(&storedata.RepoQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	if current.IsRemote() {
		if err := storeapprepo.New().DeleteByRepoKey(current.Key); err != nil {
			return err
		}
	}
	if err := storereporepo.New().Delete(id); err != nil {
		return err
	}
	logger.Info(`删除商店仓库源`, zap.Uint(`id`, id), zap.String(`name`, current.Name))
	return nil
}

// SyncAll 同步全部启用的仓库源，返回成功同步的应用总数
func (s *StoreService) SyncAll() (int, error) {
	repos, err := storereporepo.New().ListEnabled()
	if err != nil {
		return 0, err
	}
	return s.syncRepos(repos)
}

// syncRepos 逐个同步仓库源；单个源失败不阻断其余源。
func (s *StoreService) syncRepos(repos []*storedata.Repo) (int, error) {
	total := 0
	var lastErr error
	for _, repo := range repos {
		count, err := s.SyncRepo(repo)
		if err != nil {
			lastErr = err
			continue
		}
		total += count
	}
	if total == 0 && lastErr != nil {
		return 0, lastErr
	}
	return total, nil
}

// SyncRepo 同步单个仓库源（拉取索引 → 逐个应用 → 落库缓存）。
//
// 单源同步最多尝试 4 次（首次 + 最多重试 3 次），每次重新计时 120 秒；
// 全部失败才记录同步错误并返回，避免一次网络抖动让该源整天停留在旧数据。
func (s *StoreService) SyncRepo(repo *storedata.Repo) (int, error) {
	if repo == nil {
		return 0, fmt.Errorf(`仓库源为空，无法同步`)
	}
	var lastErr error
	for attempt := 0; attempt <= storeSyncMaxRetries; attempt++ {
		if attempt > 0 {
			logger.Warn(`商店仓库同步失败，准备重试`,
				zap.String(`name`, repo.Name), zap.String(`url`, repo.URL),
				zap.Int(`attempt`, attempt+1), zap.Int(`max_attempts`, storeSyncMaxRetries+1),
				zap.Error(lastErr))
		}
		ctx, cancel := context.WithTimeout(context.Background(), storeSourceTimeout)
		count, err := s.syncRepoOnce(ctx, repo)
		cancel()
		if err == nil {
			return count, nil
		}
		lastErr = err
	}
	s.recordSyncError(repo, lastErr)
	return 0, lastErr
}

// syncRepoOnce 执行一次同步尝试（受 ctx 的源级超时约束）。
func (s *StoreService) syncRepoOnce(ctx context.Context, repo *storedata.Repo) (int, error) {
	index, raw, err := s.loadStoreIndexContext(ctx, repo)
	if err != nil {
		return 0, err
	}
	// 索引（index.toml）声明的唯一 KEY 优先于自动生成（TOML 配置定义、面板只读）
	s.applyStoreIndexKey(repo, index.Key)
	// 同步前 KEY 必须非空（应用登记与安装目录都依赖它），为空则按地址补齐
	if strings.TrimSpace(repo.Key) == `` {
		if keyErr := s.generateRepoKeyInto(repo); keyErr == nil {
			if updErr := storereporepo.New().Update(repo); updErr != nil {
				logStoreWarn(`写入仓库唯一 KEY 失败`, repo, updErr)
			}
		} else {
			logStoreWarn(`生成仓库唯一 KEY 失败`, repo, keyErr)
		}
	}
	idents := make([]string, 0, len(index.Apps))
	synced := 0
	// 官方商店的应用会被补写默认自定义网络（见 store_network_official.go）：
	// 补了什么写进同步日志，免得用户对着编排里多出来的 networks 段发懵
	if isOfficialStoreRepo(repo) {
		logger.Info(`官方商店同步：应用描述将补写默认自定义网络`,
			zap.String(`network`, officialStoreNetworkNoteOf()))
	}
	for _, entry := range index.Apps {
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf(`仓库同步超过 %s：%w`, storeSourceTimeout, err)
		}
		spec, specErr := s.fetchStoreAppContext(ctx, repo, raw, entry)
		if specErr != nil {
			// 超时后继续处理剩余应用只会把「部分写入」当成成功，直接让整次尝试失败并重试
			if ctx.Err() != nil {
				return 0, fmt.Errorf(`仓库同步超过 %s：%w`, storeSourceTimeout, ctx.Err())
			}
			logStoreWarn(`同步商店应用失败`, repo, specErr)
			continue
		}
		if spec.Ident == `` {
			spec.Ident = strings.TrimSpace(entry.Ident)
		}
		if spec.Ident == `` {
			continue
		}
		idents = append(idents, spec.Ident)
		if err := storeapprepo.New().Upsert(s.specToModel(repo.Key, spec, entry)); err != nil {
			logStoreWarn(`写入商店应用失败`, repo, err)
			continue
		}
		// 同步阶段持久化实际镜像 tag（制品库查询失败则清空，展示回退注册版本）
		s.refreshStoreImageTag(repo.Key, spec)
		synced++
	}
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf(`仓库同步超过 %s：%w`, storeSourceTimeout, err)
	}
	if err := storeapprepo.New().DeleteByRepoKeyExcept(repo.Key, idents); err != nil {
		logStoreWarn(`清理商店过期应用失败`, repo, err)
	}
	if err := storereporepo.New().UpdateSyncState(repo.Id, synced, ``); err != nil {
		logStoreWarn(`更新仓库同步状态失败`, repo, err)
	}
	logger.Info(`商店仓库同步完成`, zap.String(`name`, repo.Name), zap.Int(`apps`, synced))
	return synced, nil
}

// syncRepoQuietly 后台静默同步（新增仓库源时使用）
func (s *StoreService) syncRepoQuietly(repo *storedata.Repo) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Error(`商店仓库同步异常`, zap.String(`url`, repo.URL), zap.Any(`panic`, r))
			}
		}()
		if _, err := s.SyncRepo(repo); err != nil {
			logStoreWarn(`商店仓库首次同步失败`, repo, err)
		}
	}()
}

// LastSyncTime 返回最近一次同步的 Unix 秒（供概览展示缺省值）
func (s *StoreService) LastSyncTime() uint {
	return util.ToUint(time.Now().Unix())
}

// recordSyncError 记录仓库同步失败原因（不阻断其它仓库）
func (s *StoreService) recordSyncError(repo *storedata.Repo, err error) {
	message := `未知错误`
	if err != nil {
		message = err.Error()
	}
	if len(message) > 400 {
		message = message[:400]
	}
	logStoreWarn(`同步商店仓库失败`, repo, err)
	if updateErr := storereporepo.New().UpdateSyncState(repo.Id, 0, message); updateErr != nil {
		logStoreWarn(`写入同步错误状态失败`, repo, updateErr)
	}
}
