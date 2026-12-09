// store_offline_paths.go 离线安装包的归档目录与落盘定位。
// 归档存放在 data/store/offline/packages/<ident>/，与应用安装目录
// （data/store/__offline__/<ident>/）分离：重复上传新版本不会动已安装应用的
// 工作目录，重新安装 / 升级时安装任务自行取用最新归档。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// OfflineStaging 上传暂存目录（相对面板工作根；大文件先落盘再校验，不占用内存）
func (s *StoreService) OfflineStaging() string {
	return filepath.Join(s.storeWorkRoot(), storeOfflineStagingSubdir)
}

// storeOfflinePkgDir 某离线应用的归档存放目录（与应用安装目录分离）
func (s *StoreService) storeOfflinePkgDir(ident string) string {
	return filepath.Join(s.storeWorkRoot(), storeOfflinePackagesSubdir, ident)
}

// storeOfflineDockerArchive 定位 docker 离线镜像归档（先找未压缩，再找 gzip）。
func (s *StoreService) storeOfflineDockerArchive(ident string) (string, error) {
	dir := s.storeOfflinePkgDir(ident)
	for _, name := range []string{storeOfflineDockerArchiveName, storeOfflineDockerArchiveGzName} {
		target := filepath.Join(dir, name)
		if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
			return target, nil
		}
	}
	return ``, fmt.Errorf(`未找到离线镜像归档（%s），请先在「离线安装」上传主应用包`, filepath.ToSlash(dir))
}

// storeOfflineBinaryArchive 定位二进制离线安装包。
func (s *StoreService) storeOfflineBinaryArchive(ident string) (string, error) {
	target := filepath.Join(s.storeOfflinePkgDir(ident), storeOfflineBinaryArchiveName)
	if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
		return target, nil
	}
	return ``, fmt.Errorf(`未找到离线安装包（%s），请先在「离线安装」上传主应用包`, filepath.ToSlash(filepath.Dir(target)))
}

// storeOfflinePackageArchive 定位原生包应用的离线安装包（按计划声明的格式）。
func (s *StoreService) storeOfflinePackageArchive(ident, format string) (string, error) {
	name := storeOfflinePackageDebName
	if strings.Compare(format, PackageFormatRpm) == 0 {
		name = storeOfflinePackageRpmName
	}
	target := filepath.Join(s.storeOfflinePkgDir(ident), name)
	if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
		return target, nil
	}
	return ``, fmt.Errorf(`未找到离线安装包（%s），请先在「离线安装」上传 %s 安装包`,
		filepath.ToSlash(target), format)
}

// storeOfflineRemoveSiblingArchives 清理同目录下除 keep 之外的历史归档。
// 重复上传换压缩格式时落盘名不同（images.tar ↔ images.tar.gz），旧包残留会让
// 安装步骤按优先级取用到过期归档；逐个删除，失败仅记日志（下次上传再清）。
func storeOfflineRemoveSiblingArchives(pkgDir, keep string) {
	for _, name := range []string{storeOfflineDockerArchiveName, storeOfflineDockerArchiveGzName, storeOfflineBinaryArchiveName, storeOfflinePackageDebName, storeOfflinePackageRpmName} {
		if strings.Compare(name, keep) == 0 {
			continue
		}
		target := filepath.Join(pkgDir, name)
		if _, err := os.Stat(target); err != nil {
			continue
		}
		if err := os.Remove(target); err != nil {
			logger.Warn(`清理离线安装包历史归档失败`, zap.String(`dir`, pkgDir), zap.String(`file`, name), zap.Error(err))
		}
	}
}
