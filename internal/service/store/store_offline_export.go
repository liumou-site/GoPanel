// store_offline_export.go 已安装应用导出为离线安装包：数据源加载、导出预览
// 与规范文件名。导出产物为**单个** gzip 压缩组合包（内含专用配置 app.toml 与
// 主应用包，打包见 store_offline_export_package.go），可直接拿到另一台机器的
// 应用商店「离线安装」导入：
//   - 专用配置文件：由应用描述原文改写——架构仅保留当前宿主机架构
//     （导出包不可跨架构安装）、部署类型固化为安装时所选类型、版本取实际
//     安装版本；compose 模板保持应用描述原文，镜像引用按本机安装时解析的
//     实际值固化（渠道镜像与镜像参数钉为具体值），保证目标机安装渲染出的
//     镜像与主应用包内容一致（生成见 store_offline_export_config.go）；
//   - 主应用包：docker 应用为 docker save 打包本机实际运行的镜像
//     （compose config 解析，gzip 流式压缩落盘）；binary 应用为工作目录
//     重打包（排除 .env / .env.example，含密钥的变量文件不进导出包），
//     离线导入的应用直接复用当时上传的原包（最干净）
//     （打包见 store_offline_export_archive.go）。
//
// 导出文件名统一规范：gopanel-<ident>-<version>-<arch>-offline.tar.gz
// （包内条目为落盘规范短名 app.toml 与 images.tar.gz / app.tar.gz），
// ident 与版本号按安全字符集净化，保证跨平台文件名合法。
package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

// 导出包落盘与执行参数
const (
	storeExportDockerSaveTimeout = 1800 // docker save 超时（秒，大镜像可能数分钟）
	storeExportTempPrefix        = `export-`
	// storeExportFilePrefix 导出文件名统一前缀（与运行日志导出 gopanel-logs-*.zip 同规范）
	storeExportFilePrefix = `gopanel`
)

// storeExportNameSanitizeRe 导出文件名的合法字符集：ident 本身已受限，
// 版本号可能含 + / 空格等，统一折叠为 _，保证跨平台文件名合法
var storeExportNameSanitizeRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// StoreExportPreview 导出预览：导出对话据此展示应用信息、架构限定、
// 单文件组合包的规范文件名与不可导出原因。
type StoreExportPreview struct {
	ID          uint     `json:"id"`                 // 安装记录 ID
	Ident       string   `json:"ident"`              // 应用标识
	Name        string   `json:"name"`               // 应用名
	Version     string   `json:"version"`            // 导出版本（实际安装的版本）
	Type        string   `json:"type"`               // 导出部署类型：docker / binary / package
	Arch        string   `json:"arch"`               // 导出包限定架构（当前宿主机 GOARCH）
	Images      []string `json:"images,omitempty"`   // docker：将打包进主应用包的镜像清单
	Offline     bool     `json:"offline"`            // 是否离线导入的应用（主应用包直接复用原包）
	PackageName string   `json:"package_name"`       // 单文件组合包规范文件名
	ConfigName  string   `json:"config_name"`        // 包内专用配置文件条目名
	ArchiveName string   `json:"archive_name"`       // 包内主应用包条目名
	Problems    []string `json:"problems,omitempty"` // 阻断导出的问题（存在时对应下载接口返回 400）
	Warnings    []string `json:"warnings,omitempty"` // 不阻断导出的提示
}

// storeExportSource 导出的数据源：安装记录 + 应用记录 + 解析后的应用描述。
type storeExportSource struct {
	installed *storedata.Installed
	app       *storedata.App
	spec      *StoreAppSpec
	typ       string // 导出的部署类型（安装时固化的类型，缺省取应用主类型）
	version   string // 导出版本号（实际安装的版本，缺省取应用描述版本）
	workDir   string // 应用工作目录绝对路径
}

// loadExportSource 加载导出数据源并做基础校验（应用描述缺失 / 类型不支持即拒绝）。
func (s *StoreService) loadExportSource(id uint) (*storeExportSource, error) {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, fmt.Errorf(`%w: 安装记录不存在`, berrors.ErrNotFound)
		}
		return nil, err
	}
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{
		RepoKey: &installed.RepoKey, Ident: &installed.Ident,
	})
	if err != nil || app == nil {
		// 老记录仓库键缺失等场景退回按标识匹配
		app, err = storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident})
		if err != nil {
			return nil, fmt.Errorf(`应用描述缺失（商店应用记录不存在），无法导出：请从应用市场重新同步或重新安装后再导出`)
		}
	}
	if strings.Compare(strings.TrimSpace(app.Spec), ``) == 0 {
		return nil, fmt.Errorf(`应用描述内容为空，无法导出`)
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, fmt.Errorf(`应用描述解析失败，无法导出：%v`, err)
	}
	typ := storeInstalledType(installed)
	if strings.Compare(typ, StoreTypeDocker) != 0 && strings.Compare(typ, StoreTypeBinary) != 0 && strings.Compare(typ, StoreTypePackage) != 0 {
		typ = spec.Type
	}
	version := strings.TrimSpace(installed.Version)
	if strings.Compare(version, ``) == 0 {
		version = spec.Version
	}
	return &storeExportSource{
		installed: installed,
		app:       app,
		spec:      spec,
		typ:       typ,
		version:   version,
		workDir:   absStorePath(installed.WorkDir),
	}, nil
}

// storeExportBaseName 导出文件名公共段：gopanel-<ident>-<version>-<arch>
// （ident 与版本号经安全字符集净化，其余字符折叠为 _）
func storeExportBaseName(ident, version string) string {
	arch := HostArch()
	clean := func(v string) string {
		v = storeExportNameSanitizeRe.ReplaceAllString(strings.TrimSpace(v), `_`)
		return strings.Trim(v, `-.`)
	}
	return fmt.Sprintf(`%s-%s-%s-%s`, storeExportFilePrefix, clean(ident), clean(version), arch)
}

// storeExportArchiveEntryName 组合包内主应用包的条目名（与离线归档落盘规范一致）。
func storeExportArchiveEntryName(typ string) string {
	if strings.Compare(typ, StoreTypeBinary) == 0 {
		return storeOfflineBinaryArchiveName
	}
	return storeOfflineDockerArchiveGzName
}

// storeExportPackageEntryName 原生包导出时的包内条目名（按元数据里的格式）。
func storeExportPackageEntryName(workDir string) string {
	meta := storePackageReadMeta(workDir)
	if strings.Compare(meta.Format, PackageFormatRpm) == 0 {
		return storeOfflinePackageRpmName
	}
	return storeOfflinePackageDebName
}

// storeExportTempPath 在离线包暂存目录创建导出临时文件（下载完成即删除）
func (s *StoreService) storeExportTempPath() (string, error) {
	staging := s.OfflineStaging()
	if err := os.MkdirAll(staging, 0o750); err != nil {
		return ``, err
	}
	return filepath.Join(staging, storeExportTempPrefix+fmt.Sprintf(`%d.tar.gz`, time.Now().UnixNano())), nil
}

// InstalledExportPreview 生成导出预览：不打包，只核对可导出性并给出单文件
// 组合包与包内条目的规范文件名。Problems 非空时下载接口会拒绝导出（对话里直接展示原因）。
// Problems 非空时下载接口会拒绝导出（对话里直接展示原因）。
func (s *StoreService) InstalledExportPreview(id uint) (*StoreExportPreview, error) {
	src, err := s.loadExportSource(id)
	if err != nil {
		return nil, err
	}
	base := storeExportBaseName(src.spec.Ident, src.version)
	preview := &StoreExportPreview{
		ID:          id,
		Ident:       src.spec.Ident,
		Name:        src.installed.AppName,
		Version:     src.version,
		Type:        src.typ,
		Arch:        HostArch(),
		Offline:     strings.Compare(src.app.RepoKey, StoreOfflineRepoKey) == 0,
		PackageName: storeExportPackageName(base),
		ConfigName:  storeOfflineConfigName,
		ArchiveName: storeExportArchiveEntryName(src.typ),
	}
	if strings.Compare(preview.Name, ``) == 0 {
		preview.Name = src.spec.Name
	}
	switch src.typ {
	case StoreTypeDocker:
		s.fillDockerExportPreview(src, preview)
	case StoreTypeBinary:
		s.fillBinaryExportPreview(src, preview)
	case StoreTypePackage:
		s.fillPackageExportPreview(src, preview)
	default:
		preview.Problems = append(preview.Problems, fmt.Sprintf(`不支持的部署类型 %q（仅支持 docker / binary / package）`, src.typ))
	}
	// 目标机渲染模拟：用导出配置的参数默认值渲染 compose 镜像引用，
	// 与本机实际镜像对不上的条目提前给出提示（离线安装的就绪核对会兜底报错）
	preview.Warnings = append(preview.Warnings, s.exportRenderWarnings(src)...)
	return preview, nil
}

// fillDockerExportPreview docker 应用：读取工作目录 compose 的实际镜像清单。
func (s *StoreService) fillDockerExportPreview(src *storeExportSource, preview *StoreExportPreview) {
	composePath := filepath.Join(src.workDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		preview.Problems = append(preview.Problems, `工作目录缺少 compose.yaml，无法确定应用镜像（可能安装未完成），请重新安装后再导出`)
		return
	}
	images, err := storeComposeImages(src.workDir)
	if err != nil {
		preview.Problems = append(preview.Problems, fmt.Sprintf(`读取编排镜像清单失败：%v`, err))
		return
	}
	if len(images) == 0 {
		preview.Problems = append(preview.Problems, `编排未引用任何镜像（或镜像引用未解析），没有可打包的内容`)
		return
	}
	preview.Images = images
}

// fillPackageExportPreview 原生包应用：核对工作目录中的安装包，离线导入时复用原包。
func (s *StoreService) fillPackageExportPreview(src *storeExportSource, preview *StoreExportPreview) {
	preview.ArchiveName = storeExportPackageEntryName(src.workDir)
	meta := storePackageReadMeta(src.workDir)
	if strings.Compare(src.app.RepoKey, StoreOfflineRepoKey) == 0 {
		if _, err := s.storeOfflinePackageArchive(src.spec.Ident, meta.Format); err == nil {
			preview.Warnings = append(preview.Warnings, `该应用为离线导入：主应用包直接复用导入时的原始安装包`)
			return
		}
	}
	target := filepath.Join(src.workDir, storePackageFile(meta.Format))
	if _, err := os.Stat(target); err != nil {
		preview.Problems = append(preview.Problems,
			fmt.Sprintf(`工作目录中未找到安装包 %s（可能已被清理），无法导出`, storePackageFile(meta.Format)))
	}
}

// fillBinaryExportPreview binary 应用：核对声明的可执行文件在工作目录内。
func (s *StoreService) fillBinaryExportPreview(src *storeExportSource, preview *StoreExportPreview) {
	if src.spec.Binary == nil {
		preview.Problems = append(preview.Problems, `应用描述缺少 [binary] 段，无法导出`)
		return
	}
	binaryPath := storeBinaryResolveArch(src.spec.Binary.BinaryPath)
	abs := filepath.Join(src.workDir, filepath.FromSlash(binaryPath))
	if info, err := os.Stat(abs); err != nil || info.IsDir() {
		preview.Problems = append(preview.Problems,
			fmt.Sprintf(`工作目录中未找到声明的可执行文件 %s（可能已被清理），无法打包主应用包`, binaryPath))
		return
	}
	if strings.Compare(src.app.RepoKey, StoreOfflineRepoKey) == 0 {
		if _, err := s.storeOfflineBinaryArchive(src.spec.Ident); err == nil {
			preview.Warnings = append(preview.Warnings, `该应用为离线导入：主应用包直接复用导入时的原始安装包`)
			return
		}
	}
	preview.Warnings = append(preview.Warnings,
		`主应用包由应用工作目录重新打包（排除 .env / .env.example），可执行文件声明路径：`+binaryPath)
}
