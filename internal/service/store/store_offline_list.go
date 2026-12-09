// store_offline_list.go 离线导入应用的列表与删除：
//   - OfflineApps 列出全部离线应用（复用应用市场视图，供「离线安装」标签页
//     展示与重复安装 / 覆盖式升级）；
//   - OfflineAppDelete 删除未安装的离线应用（应用记录 + 归档目录一并清理）。
package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// offlineOverviewSpecs 汇总全部离线应用的分类 / 作者，供商店概览统计扣除。
// 解析失败的应用跳过（其记录本身就不应影响统计）。
func (s *StoreService) offlineOverviewSpecs() ([]*StoreAppSpec, error) {
	key := StoreOfflineRepoKey
	rows, err := storeapprepo.New().List(&storedata.AppQueryRequest{RepoKey: &key})
	if err != nil {
		return nil, err
	}
	out := make([]*StoreAppSpec, 0, len(rows))
	for _, app := range rows {
		spec, err := ParseStoreApp([]byte(app.Spec))
		if err != nil {
			continue
		}
		out = append(out, spec)
	}
	return out, nil
}

// OfflineApps 列出已导入的离线应用（安装向导复用 StoreAppView 视图）。
func (s *StoreService) OfflineApps() ([]*StoreAppView, error) {
	key := StoreOfflineRepoKey
	rows, err := storeapprepo.New().List(&storedata.AppQueryRequest{RepoKey: &key})
	if err != nil {
		return nil, err
	}
	installedIdents, err := storeinstalledrepo.New().ListIdents()
	if err != nil {
		return nil, err
	}
	views := make([]*StoreAppView, 0, len(rows))
	for _, app := range rows {
		spec, specErr := ParseStoreApp([]byte(app.Spec))
		if specErr != nil {
			logger.Warn(`解析离线应用描述失败`, zap.String(`ident`, app.Ident), zap.Error(specErr))
			continue
		}
		view := s.toViewWithRepo(app, spec, nil)
		view.RepoName = `离线导入` // 卡片来源标签：避免展示生硬的仓库键 __offline__
		view.Installed = installedIdents[app.Ident]
		if view.Installed {
			view.Upgradable = false // 离线应用不参与在线升级检测
		}
		views = append(views, view)
	}
	return views, nil
}

// OfflineAppDelete 删除离线导入的应用（应用记录 + 归档目录）。
// 仅限仓库键 __offline__ 的应用（商店应用走仓库同步管理）；已安装记录存在时
// 拒绝删除（先卸载应用，避免出现「装着一半的记录找不到应用」）。
func (s *StoreService) OfflineAppDelete(id uint) error {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	if strings.Compare(app.RepoKey, StoreOfflineRepoKey) != 0 {
		return fmt.Errorf(`%w: 仅离线导入的应用可在此删除，商店应用请在仓库源中管理`, berrors.ErrInvalidInput)
	}
	installed, ierr := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &app.Ident})
	if ierr != nil && !errors.Is(ierr, berrors.ErrNotFound) {
		return fmt.Errorf(`查询安装记录失败: %v`, ierr)
	}
	if ierr == nil && installed != nil {
		return fmt.Errorf(`%w: 应用 %s 已安装（或安装任务进行中），请先卸载后再删除离线安装包`, berrors.ErrInvalidInput, app.Ident)
	}
	if err := storeapprepo.New().DeleteByID(id); err != nil {
		return fmt.Errorf(`删除应用记录失败: %v`, err)
	}
	pkgDir := s.storeOfflinePkgDir(app.Ident)
	if err := os.RemoveAll(pkgDir); err != nil {
		// 记录已删除：目录残留不影响功能（重复导入会重建），仅记日志
		logger.Warn(`删除离线安装包目录失败`, zap.String(`dir`, pkgDir), zap.Error(err))
		return fmt.Errorf(`已删除应用记录，但归档目录清理失败（%v），可手工清理 %s`, err, filepath.ToSlash(pkgDir))
	}
	logger.Info(`离线导入应用已删除`,
		zap.Uint(`id`, id), zap.String(`ident`, app.Ident), zap.String(`version`, app.Version))
	return nil
}
