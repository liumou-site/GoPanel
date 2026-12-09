// store_repo_key.go 仓库源唯一 KEY（appid）。
//
// KEY 是仓库源在面板内的稳定标识：应用登记（App.RepoKey）、安装目录
// （data/store/<key>/<ident>）都以它为准——URL 会随地址写法变化且含
// `://` 这类无法进入目录名的字符，不能作为目录依据。
//
// KEY 的定义权在商店的 TOML 配置文件：仓库索引 index.toml 顶层声明
// `key = "..."`（由商店作者定义，面板只读采用，前端不可修改）。
// 索引未声明时按仓库地址自动生成兜底（同一地址恒定同一 KEY），
// 新建仓库源时即生成；KEY 发生变化时登记随迁移（见 applyStoreIndexKey）。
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

// generateRepoKeyInto 为仓库源生成兜底 KEY 并写入实体（索引未声明 key 时即为最终值）。
func (s *StoreService) generateRepoKeyInto(repo *storedata.Repo) error {
	key, err := s.generateRepoKey(repo)
	if err != nil {
		return err
	}
	repo.Key = key
	return nil
}

// generateRepoKey 按仓库地址自动生成 KEY（索引未声明 key 时的兜底），
// 冲突时追加序号 -2 / -3…，结果恒定可复现。
func (s *StoreService) generateRepoKey(repo *storedata.Repo) (string, error) {
	base := storeRepoKeySlug(repo.URL)
	if strings.Compare(base, ``) == 0 {
		return ``, fmt.Errorf("%w: 无法根据仓库地址生成唯一 KEY", berrors.ErrInvalidInput)
	}
	key := base
	for i := 2; ; i++ {
		taken, err := s.repoKeyOwner(key)
		if err != nil {
			return ``, err
		}
		if taken == 0 {
			return key, nil
		}
		key = fmt.Sprintf(`%s-%d`, base, i)
	}
}

// repoKeyOwner 返回占用该 KEY 的仓库源 ID（未占用返回 0）
func (s *StoreService) repoKeyOwner(key string) (uint, error) {
	repo, err := storereporepo.New().GetBy(&storedata.RepoQueryRequest{Key: &key})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return 0, nil
		}
		return 0, err
	}
	return repo.Id, nil
}

// applyStoreIndexKey 采用仓库索引（index.toml）声明的 KEY：TOML 配置定义、
// 面板只读。声明缺省时保留现有 KEY（新建仓库源已在创建时按地址生成兜底值）；
// 声明不合法或已被其它仓库源占用时告警并沿用现有 KEY，不阻断同步。
// KEY 发生变化时把旧键下的登记迁移到新键（应用目录随之切换，记录同步回写）。
func (s *StoreService) applyStoreIndexKey(repo *storedata.Repo, declared string) {
	key := strings.ToLower(strings.TrimSpace(declared))
	if strings.Compare(key, ``) == 0 || strings.Compare(key, repo.Key) == 0 {
		return
	}
	if !storeRepoKeyValid(key) {
		logger.Warn(`仓库索引声明的唯一 KEY 不合法，沿用现有 KEY`,
			zap.String(`declared`, declared), zap.String(`key`, repo.Key))
		return
	}
	if owner, err := s.repoKeyOwner(key); err != nil || (owner != 0 && owner != repo.Id) {
		logger.Warn(`仓库索引声明的唯一 KEY 已被其它仓库源占用，沿用现有 KEY`,
			zap.String(`declared`, key), zap.Uint(`repo_id`, repo.Id), zap.Error(err))
		return
	}
	old := repo.Key
	repo.Key = key
	if err := storereporepo.New().Update(repo); err != nil {
		logger.Warn(`写入仓库索引声明的唯一 KEY 失败，沿用现有 KEY`,
			zap.Uint(`repo_id`, repo.Id), zap.String(`key`, key), zap.Error(err))
		repo.Key = old
		return
	}
	logger.Info(`仓库唯一 KEY 已按索引声明更新`,
		zap.Uint(`repo_id`, repo.Id), zap.String(`old`, old), zap.String(`key`, key))
	// KEY 变更：旧键下的登记迁移到新键
	s.migrateRepoKeyRegistrations(repo, old)
}

// migrateRepoKeyRegistrations 把该仓库源在旧 KEY 下登记的应用与安装记录
// 迁移到当前 KEY 下（幂等；键相同或无匹配行时空操作）。
// UK 冲突（如两个旧键下存在同一应用标识）仅告警，不阻断同步。
func (s *StoreService) migrateRepoKeyRegistrations(repo *storedata.Repo, old string) {
	if strings.Compare(strings.TrimSpace(repo.Key), ``) == 0 {
		return
	}
	old = strings.TrimSpace(old)
	if strings.Compare(old, ``) == 0 || strings.Compare(old, repo.Key) == 0 {
		return
	}
	if err := storeapprepo.New().UpdateRepoKey(old, repo.Key); err != nil {
		logger.Warn(`迁移应用记录的仓库键失败`,
			zap.String(`old`, old), zap.String(`key`, repo.Key), zap.Error(err))
	}
	if err := storeinstalledrepo.New().UpdateRepoKey(old, repo.Key); err != nil {
		logger.Warn(`迁移安装记录的仓库键失败`,
			zap.String(`old`, old), zap.String(`key`, repo.Key), zap.Error(err))
	}
}
