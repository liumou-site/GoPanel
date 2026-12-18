package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

// SyncRepo 同步单个仓库源（拉取索引 → 逐个应用 → 落库缓存）。
//
// 单源同步最多尝试 4 次（首次 + 最多重试 3 次），不设源级总超时；
// 单次请求由 HTTP 客户端超时兜底，整条链路交给后台任务，取消/终止时随父 ctx 退出。
// 全部失败才记录同步错误并返回，避免一次网络抖动让该源整天停留在旧数据。
func (s *StoreService) SyncRepo(repo *storedata.Repo) (int, error) {
	return s.syncRepoWithContext(context.Background(), repo, nil, nil)
}

// syncRepoWithContext 可取消的仓库同步：logf 非空时把尝试过程写进任务日志。
// 日志会带上每次尝试的耗时与失败原因，方便区分「网络一直挂住」与「应用太多跑不完」。
func (s *StoreService) syncRepoWithContext(ctx context.Context, repo *storedata.Repo,
	logf func(string, ...any), progress func(int)) (int, error) {
	if repo == nil {
		return 0, fmt.Errorf(`仓库源为空，无法同步`)
	}
	total := storeSyncMaxRetries + 1
	var lastErr error
	for attempt := 0; attempt <= storeSyncMaxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if logf != nil {
			logf(`第 %d/%d 次同步开始：%s（分支 %s）`,
				attempt+1, total, repo.URL, storeRepoBranchLabel(repo))
		}
		started := time.Now()
		count, err := s.syncRepoOnce(ctx, repo, logf, progress)
		elapsed := time.Since(started).Round(time.Millisecond)
		if err == nil {
			if logf != nil {
				logf(`第 %d/%d 次同步成功：%d 个应用，耗时 %s`, attempt+1, total, count, elapsed)
			}
			return count, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if logf != nil {
			logf(`第 %d/%d 次同步失败（耗时 %s）：%v`, attempt+1, total, elapsed, err)
		}
		logger.Warn(`商店仓库同步失败`,
			zap.String(`name`, repo.Name), zap.String(`url`, repo.URL),
			zap.Int(`attempt`, attempt+1), zap.Int(`max_attempts`, total),
			zap.Duration(`elapsed`, elapsed), zap.Error(err))
	}
	s.recordSyncError(repo, lastErr)
	return 0, lastErr
}

// syncRepoBatch 串行同步一组仓库源：单源失败只记录并继续，返回成功应用总数与
// 失败摘要。定时更新与主动触发共用这一份编排，避免两条路径行为漂移；
// 单个源内部的应用描述由 syncRepoOnce 并发拉取。
func (s *StoreService) syncRepoBatch(ctx context.Context, repos []*storedata.Repo,
	logf func(string, ...any), progress func(int)) (int, []string) {
	apps := 0
	failures := make([]string, 0, len(repos))
	totalRepos := len(repos)
	for i, repo := range repos {
		repoProgress := func(percent int) {
			if progress == nil || totalRepos <= 0 {
				return
			}
			if percent < 0 {
				percent = 0
			} else if percent > 100 {
				percent = 100
			}
			progress((i*100 + percent) / totalRepos)
		}
		if progress != nil {
			repoProgress(0)
		}
		count, err := s.syncRepoWithContext(ctx, repo, logf, repoProgress)
		if err != nil {
			if logf != nil {
				logf(`✖ 仓库 %s 同步失败：%v`, repo.Name, err)
			}
			logger.Warn(`商店仓库同步最终失败`,
				zap.String(`name`, repo.Name), zap.String(`url`, repo.URL), zap.Error(err))
			failures = append(failures, fmt.Sprintf(`%s: %v`, repo.Name, err))
			if ctx.Err() != nil {
				return apps, failures
			}
			continue
		}
		apps += count
		if logf != nil {
			logf(`✔ 仓库 %s 同步完成，共 %d 个应用`, repo.Name, count)
		}
		if progress != nil {
			repoProgress(100)
		}
	}
	return apps, failures
}

// storeAppSyncConcurrency 单个仓库源内应用描述的并发拉取上限。
// 描述读取/解析是 IO + CPU 混合，8 路足够；落库仍串行，避免 SQLite 写锁竞争。
const storeAppSyncConcurrency = 8

// storeAppSyncResult 单个应用描述的并发拉取结果（由主协程统一落库与记日志）。
type storeAppSyncResult struct {
	index   int
	entry   StoreEntry
	spec    *StoreAppSpec
	err     error
	elapsed time.Duration
}

// fetchStoreAppsConcurrently 并发拉取应用描述，按完成顺序返回；单项失败只带
// err 返回，不中断其余项。ctx 取消后停止派发并等待在途请求结束。
func (s *StoreService) fetchStoreAppsConcurrently(ctx context.Context, load storeAppLoad,
	apps []StoreEntry, onProgress func(done, total int)) []storeAppSyncResult {
	total := len(apps)
	var completed atomic.Int32
	results := make(chan storeAppSyncResult, total)
	sem := make(chan struct{}, storeAppSyncConcurrency)
	var wg sync.WaitGroup
scheduling:
	for i, entry := range apps {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break scheduling
		}
		wg.Add(1)
		go func(i int, entry StoreEntry) {
			defer wg.Done()
			defer func() { <-sem }()
			started := time.Now()
			spec, err := s.fetchStoreAppAt(ctx, load, entry)
			results <- storeAppSyncResult{
				index:   i,
				entry:   entry,
				spec:    spec,
				err:     err,
				elapsed: time.Since(started).Round(time.Millisecond),
			}
			if onProgress != nil {
				onProgress(int(completed.Add(1)), total)
			}
		}(i, entry)
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	collected := make([]storeAppSyncResult, 0, total)
	for res := range results {
		collected = append(collected, res)
	}
	return collected
}

// syncRepoOnce 执行一次同步尝试（随父 ctx 取消；单次请求由 HTTP 客户端超时兜底）。
// 远端 Git 仓库先浅克隆到本地缓存再解析，整次同步只走一次网络传输。
// 应用描述并发拉取，单个应用失败只记日志并跳过，不影响其余应用。
// logf 非空时输出索引与每个应用的拉取耗时，便于定位单请求挂住还是应用数量过多。
func (s *StoreService) syncRepoOnce(ctx context.Context, repo *storedata.Repo,
	logf func(string, ...any), progress func(int)) (int, error) {
	localRoot := s.prepareStoreRepoCheckout(ctx, repo, logf)
	indexLabel := storeRepoFileLabel(repo, ``)
	if strings.Compare(localRoot, ``) != 0 {
		indexLabel = filepath.Join(localRoot, storeIndexFile)
	}
	if logf != nil {
		logf(`拉取仓库索引：%s`, indexLabel)
	}
	indexStarted := time.Now()
	index, raw, err := s.loadStoreIndexAt(ctx, repo, localRoot)
	if err != nil {
		return 0, fmt.Errorf(`拉取仓库索引 %s 失败（耗时 %s）：%w`,
			indexLabel, time.Since(indexStarted).Round(time.Millisecond), err)
	}
	if logf != nil {
		logf(`仓库索引加载完成：%d 个应用，耗时 %s`,
			len(index.Apps), time.Since(indexStarted).Round(time.Millisecond))
	}
	// 索引（index.toml）声明的唯一 KEY 优先于自动生成（TOML 配置定义、面板只读）
	s.applyStoreIndexKey(repo, index.Key)
	// 同步前 KEY 必须非空（应用登记与安装目录都依赖它），为空则按地址补齐
	if strings.Compare(strings.TrimSpace(repo.Key), ``) == 0 {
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
	total := len(index.Apps)
	load := storeAppLoad{repo: repo, raw: raw, localRoot: localRoot}
	fetchProgress := func(done, total int) {
		if progress == nil || total <= 0 {
			return
		}
		progress(done * 100 / total)
	}
	for _, res := range s.fetchStoreAppsConcurrently(ctx, load, index.Apps, fetchProgress) {
		label := storeEntryLabel(res.entry)
		if res.err != nil {
			// 取消后继续处理只会把「部分写入」当成成功，结束循环后统一返回取消错误
			if ctx.Err() != nil {
				continue
			}
			if logf != nil {
				logf(`⚠ [%d/%d] %s 拉取失败（耗时 %s）：%v`,
					res.index+1, total, label, res.elapsed, res.err)
			}
			logStoreWarn(`同步商店应用失败`, repo, res.err)
			continue
		}
		spec := res.spec
		if strings.Compare(spec.Ident, ``) == 0 {
			spec.Ident = strings.TrimSpace(res.entry.Ident)
		}
		if strings.Compare(spec.Ident, ``) == 0 {
			continue
		}
		idents = append(idents, spec.Ident)
		if err := storeapprepo.New().Upsert(s.specToModel(repo.Key, spec, res.entry)); err != nil {
			logStoreWarn(`写入商店应用失败`, repo, err)
			continue
		}
		synced++
		if logf != nil {
			logf(`[%d/%d] %s 已同步（描述 %s）`, res.index+1, total, label, res.elapsed)
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf(`仓库同步已取消（已完成 %d/%d 个应用）：%w`, synced, total, err)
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
