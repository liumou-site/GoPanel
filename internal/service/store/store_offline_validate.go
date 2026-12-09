// store_offline_validate.go 离线安装主应用包的类型一致性校验：
// 按应用描述声明的部署类型核对上传的归档（docker 校验镜像归档，binary 校验
// 压缩包），并决定归档落盘名（docker 按 gzip 与否落在 images.tar[.gz]，binary
// 固定 app.tar.gz）。归档内容解析见 store_offline_archive.go。
package service

import (
	"strings"
)

// validateOfflineArchive 校验主应用包与类型一致，并决定归档落盘名。
// 返回：docker 镜像清单（binary 为空）、落盘文件名、附加警告、错误。
func (s *StoreService) validateOfflineArchive(spec *StoreAppSpec, archivePath, archiveName string) ([]string, string, []string, error) {
	name := strings.TrimSpace(archiveName)
	if strings.Compare(name, ``) == 0 {
		return nil, ``, nil, offlineInvalid(`主应用包文件名不能为空`)
	}
	switch spec.Type {
	case StoreTypeDocker:
		return s.validateOfflineDockerArchive(spec, archivePath, name)
	case StoreTypeBinary:
		return s.validateOfflineBinaryArchive(spec, archivePath, name)
	case StoreTypePackage:
		return s.validateOfflinePackageArchive(spec, name)
	default:
		return nil, ``, nil, offlineInvalid(`不支持的应用类型 %q（仅支持 docker / binary / package）`, spec.Type)
	}
}

// validateOfflineDockerArchive docker 应用：必须有 compose 模板，归档须为可解析
// 的 docker save 产物；压缩格式按上传时的原始文件名判断（暂存文件不带扩展名）。
func (s *StoreService) validateOfflineDockerArchive(spec *StoreAppSpec, archivePath, name string) ([]string, string, []string, error) {
	if strings.Compare(strings.TrimSpace(spec.Compose), ``) == 0 {
		return nil, ``, nil, offlineInvalid(`docker 应用必须在配置文件中提供 compose 模板（顶层 compose）`)
	}
	images, warning, err := storeOfflineInspectDockerArchive(archivePath, name, spec.Ident)
	if err != nil {
		return nil, ``, nil, offlineInvalid(`主应用包校验失败：%v`, err)
	}
	storeName := storeOfflineDockerArchiveName
	if isStoreOfflineGzipName(name) {
		storeName = storeOfflineDockerArchiveGzName
	}
	warnings := []string{}
	if strings.Compare(warning, ``) != 0 {
		warnings = append(warnings, warning)
	}
	return images, storeName, warnings, nil
}

// validateOfflineBinaryArchive binary 应用：仅接受 .tar.gz / .tgz，且声明的
// binary_path 必须真实存在于压缩包内（校验通过才会进入安装向导）。
func (s *StoreService) validateOfflineBinaryArchive(spec *StoreAppSpec, archivePath, name string) ([]string, string, []string, error) {
	if spec.Binary == nil {
		return nil, ``, nil, offlineInvalid(`binary 应用缺少 [binary] 描述段`)
	}
	if !strings.HasSuffix(strings.ToLower(name), `.tar.gz`) && !strings.HasSuffix(strings.ToLower(name), `.tgz`) {
		return nil, ``, nil, offlineInvalid(`二进制应用仅支持 .tar.gz / .tgz 格式的压缩包（当前：%s）`, name)
	}
	binaryPath := storeBinaryResolveArch(spec.Binary.BinaryPath)
	entries, err := storeOfflineListBinaryArchive(archivePath)
	if err != nil {
		return nil, ``, nil, offlineInvalid(`主应用包校验失败：%v`, err)
	}
	if !storeOfflineEntryExists(entries, binaryPath) {
		return nil, ``, nil, offlineInvalid(`压缩包中未找到声明的可执行文件 %s（可用 %s 列出包内容核对）`, binaryPath, name)
	}
	return nil, storeOfflineBinaryArchiveName, []string{
		`离线安装将直接解压上传的压缩包（配置文件中 [binary] url 仅用于在线安装，离线时忽略）`,
	}, nil
}

// validateOfflinePackageArchive 原生包应用：上传的 .deb / .rpm 必须落在声明的
// types 中，落盘名按格式规范化；包内容由系统包管理器在安装时校验。
func (s *StoreService) validateOfflinePackageArchive(spec *StoreAppSpec, name string) ([]string, string, []string, error) {
	if spec.Package == nil {
		return nil, ``, nil, offlineInvalid(`package 应用缺少 [package] 描述段`)
	}
	lower := strings.ToLower(name)
	var format, storeName string
	if strings.HasSuffix(lower, `.deb`) {
		format, storeName = PackageFormatDeb, storeOfflinePackageDebName
	} else if strings.HasSuffix(lower, `.rpm`) {
		format, storeName = PackageFormatRpm, storeOfflinePackageRpmName
	} else {
		return nil, ``, nil, offlineInvalid(`原生包应用仅支持 .deb / .rpm 安装包（当前：%s）`, name)
	}
	if !packageHasFormat(spec.Package.Types, format) {
		return nil, ``, nil, offlineInvalid(`上传的 %s 包不在应用声明的 types %v 中`, format, spec.Package.Types)
	}
	return nil, storeName, []string{
		`离线安装将直接交给系统包管理器安装本地安装包（不解析、不补装依赖；配置中的下载地址忽略）`,
	}, nil
}

// isStoreOfflineGzipName 判断上传文件名是否为 gzip 压缩形态（.tar.gz / .tgz / .gz）
func isStoreOfflineGzipName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, `.gz`) || strings.HasSuffix(lower, `.tgz`)
}
