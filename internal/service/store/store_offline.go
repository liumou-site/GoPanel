// store_offline.go 离线安装应用：上传安装包后复用既有安装链路。
//
// 上传入口两选一：
//   - 单文件组合包（推荐，OfflineUploadBundle / store_offline_bundle.go）：
//     应用商店导出的 gzip 压缩 tar（gopanel-<ident>-<version>-<arch>-offline.tar.gz），
//     内含专用配置 app.toml 与主应用包，解包后走两文件校验链路；
//   - 两文件（OfflineUpload，兼容存量包）：主应用包（archive）+ 专用配置文件
//     （config）。主应用包 docker 应用为 `docker save` 导出的镜像归档
//     （.tar / .tar.gz，保存为 images.tar[.gz]）；binary 应用为可分发压缩包
//     （.tar.gz，保存为 app.tar.gz）。专用配置文件与商店应用描述同规范
//     （schema gopanel.store/v1），顶层声明 ident / name / version / type
//     与应用内容（docker 提供 compose 模板，binary 提供 [binary] 段）。
//
// 上传即校验：配置文件可解析、字段齐全、架构匹配、主应用包与类型一致
// （docker 校验镜像归档含 manifest.json 并解析出镜像清单；binary 校验压缩包
// 条目安全且声明的 binary_path 确实在包内）。ident 与既有商店应用 / 安装记录
// 冲突时以警告放行（覆盖安装：安装记录按 ident 覆盖写入，见
// checkOfflineIdentConflict）。校验通过后登记一条仓库键为
// __offline__ 的商店应用记录，前端即可进入既有的安装向导；安装任务的
// 「拉取镜像 / 下载归档」步骤按请求的离线标记改为「加载本地归档 /
// 解压离线安装包」，全程无需访问外网（见 store_task_images.go 与
// store_binary_task.go）。
//
// 归档单独存放在 data/store/offline/packages/<ident>/，与应用安装目录
// （data/store/__offline__/<ident>/）分离：重复上传新版本不会动已安装应用的
// 工作目录，重新安装 / 升级时任务步骤自行取用最新归档。
// 本文件承载上传登记主流程；归档定位与清理见 store_offline_paths.go，
// 归档有效性校验见 store_offline_validate.go 与 store_offline_archive.go，
// 列表与删除见 store_offline_list.go。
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
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"

	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// StoreOfflineRepoKey 离线安装应用的专用仓库键：离线应用登记在商店应用表里，
// 但不会出现在应用市场列表 / 商店概览统计中（见 store_app_service.go 的过滤）。
const StoreOfflineRepoKey = `__offline__`

// 离线安装包落盘规范
const (
	storeOfflineConfigName          = `app.toml`      // 专用配置文件落盘名
	storeOfflineDockerArchiveName   = `images.tar`    // docker 镜像归档（未压缩）
	storeOfflineDockerArchiveGzName = `images.tar.gz` // docker 镜像归档（gzip 压缩）
	storeOfflineBinaryArchiveName   = `app.tar.gz`    // 二进制应用压缩包
	storeOfflinePackageDebName      = `app.deb`       // 原生包应用 DEB 安装包
	storeOfflinePackageRpmName      = `app.rpm`       // 原生包应用 RPM 安装包
	// StoreOfflineMaxConfigBytes 专用配置文件大小上限（1 MiB）
	StoreOfflineMaxConfigBytes = 1 << 20
	// StoreOfflineMaxArchiveBytes 主应用包大小上限（2 GiB）
	StoreOfflineMaxArchiveBytes     = 2 << 30
	storeOfflineImageLoadTimeout    = 1800               // 离线镜像加载超时（秒，大归档可能数分钟）
	storeOfflineImageInspectTimeout = 30                 // 镜像存在性探测超时（秒）
	storeOfflineStagingSubdir       = `offline/tmp`      // 上传暂存目录（相对商店工作根）
	storeOfflinePackagesSubdir      = `offline/packages` // 归档存放目录（相对商店工作根）
)

// storeOfflineIdentRe 离线应用标识的合法字符集：字母数字开头，仅字母数字 . _ -，
// 长度 ≤ 120，且为单级目录段（不含 / 与首尾点，杜绝路径穿越）。
var storeOfflineIdentRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)

// StoreOfflineUploadResult 离线安装包上传校验结果（校验通过即已完成应用登记，
// 前端凭 ID 进入既有安装向导）。
type StoreOfflineUploadResult struct {
	ID       uint     `json:"id"`               // 应用记录 ID（安装向导用）
	Ident    string   `json:"ident"`            // 应用标识
	Name     string   `json:"name"`             // 应用名
	Version  string   `json:"version"`          // 版本
	Type     string   `json:"type"`             // 部署类型：docker / binary / package
	Category string   `json:"category"`         // 分类
	Summary  string   `json:"summary"`          // 简介
	Arch     []string `json:"arch"`             // 支持架构（空 = 不限）
	Images   []string `json:"images,omitempty"` // docker 应用：镜像归档内的镜像引用
	Archive  string   `json:"archive"`          // 主应用包落盘文件名
	Warnings []string `json:"warnings"`         // 校验警告（不阻断安装）
}

// StoreIsOfflineApp 报告应用是否为离线导入（仓库键为 __offline__）。
// 安装 / 计划请求据此切换数据来源（镜像加载 / 本地解压，而非拉取 / 下载）。
func StoreIsOfflineApp(app *storedata.App) bool {
	return app != nil && strings.Compare(app.RepoKey, StoreOfflineRepoKey) == 0
}

// OfflineUpload 上传并校验离线安装包（两文件入口：配置内容 + 主应用包暂存路径），
// 校验通过后登记应用记录并返回结果。archivePath 为已落盘的临时文件绝对路径
// （handler 负责流式写入），archiveName 为原始文件名（用于判断压缩格式与归档类型）；
// 单文件组合包入口见 OfflineUploadBundle（解包后同样落到本函数）。
// 校验不通过返回包装了 berrors.ErrInvalidInput 的错误（handler 转 400）。
func (s *StoreService) OfflineUpload(configData []byte, archivePath, archiveName string) (*StoreOfflineUploadResult, error) {
	if len(configData) == 0 {
		return nil, offlineInvalid(`专用配置文件内容为空`)
	}
	if len(configData) > StoreOfflineMaxConfigBytes {
		return nil, offlineInvalid(`专用配置文件超过 1 MiB 上限`)
	}
	spec, err := ParseStoreApp(configData)
	if err != nil {
		return nil, offlineInvalid(`配置文件解析失败：%v`, err)
	}
	if err := s.checkOfflineSpec(spec); err != nil {
		return nil, err
	}
	conflicts, err := s.checkOfflineIdentConflict(spec.Ident)
	if err != nil {
		return nil, err
	}
	// 主应用包与类型一致性的有效性校验 + 归档落盘名
	images, storeName, archiveWarnings, err := s.validateOfflineArchive(spec, archivePath, archiveName)
	if err != nil {
		return nil, err
	}
	warnings := append(append([]string{}, conflicts...), archiveWarnings...)
	// 未声明架构的包无法在导入时确认与主机匹配：给出明确提示（声明了架构的包
	// 已经由 CheckStoreArch 拦截过不匹配的组合）
	if len(spec.Arch) == 0 {
		warnings = append(warnings, `配置文件未声明支持架构（arch）：无法确认主应用包与当前主机架构（`+HostArch()+
			`）一致，镜像或二进制与主机不匹配时会在安装的镜像加载 / 解压校验环节失败`)
	}
	if err := s.storeOfflineArchiveFiles(spec, configData, archivePath, storeName); err != nil {
		return nil, err
	}
	spec.Raw = configData
	if err := storeapprepo.New().Upsert(s.offlineSpecToModel(spec)); err != nil {
		return nil, fmt.Errorf(`登记离线应用失败: %v`, err)
	}
	id, err := s.offlineAppID(spec.Ident)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, `该应用通过离线安装包导入：安装时镜像从本地归档加载（binary 应用直接解压上传的压缩包），全程无需访问外网`)
	logger.Info(`离线安装包上传校验通过`,
		zap.String(`ident`, spec.Ident), zap.String(`name`, spec.Name),
		zap.String(`version`, spec.Version), zap.String(`type`, spec.Type))
	return &StoreOfflineUploadResult{
		ID:       id,
		Ident:    spec.Ident,
		Name:     spec.Name,
		Version:  spec.Version,
		Type:     spec.Type,
		Category: spec.Category,
		Summary:  spec.Summary,
		Arch:     spec.Arch,
		Images:   images,
		Archive:  storeName,
		Warnings: warnings,
	}, nil
}

// checkOfflineSpec 校验配置文件的基础字段：ident / version 必填、ident 是安全
// 目录段、部署类型单一（多类型声明无法决定归档格式）、当前主机架构受支持。
func (s *StoreService) checkOfflineSpec(spec *StoreAppSpec) error {
	if strings.Compare(strings.TrimSpace(spec.Ident), ``) == 0 {
		return offlineInvalid(`配置文件中缺少应用标识（顶层 ident）`)
	}
	if !storeOfflineIdentRe.MatchString(spec.Ident) {
		return offlineInvalid(`应用标识 %q 不合法：以字母或数字开头，仅允许字母数字 . _ -，长度不超过 120（不能包含 / 或空格）`, spec.Ident)
	}
	if strings.Compare(strings.TrimSpace(spec.Version), ``) == 0 {
		return offlineInvalid(`配置文件中缺少版本号（顶层 version）`)
	}
	// 离线安装包只承载一种部署形态：单一类型；多类型声明无法决定归档格式
	if len(spec.Types) != 1 {
		return offlineInvalid(`离线安装包仅支持单一部署类型（顶层 type = "docker" / "binary" / "package"），当前声明了 %s`, strings.Join(spec.Types, ` / `))
	}
	if err := CheckStoreArch(spec); err != nil {
		return offlineInvalid(`%v`, err)
	}
	return nil
}

// storeOfflineArchiveFiles 把主应用包与配置文件落位到归档目录：
// 暂存目录与归档目录同属商店工作根（同一文件系统），直接 rename 原子落位，
// 大归档（上限 2 GiB）无需整读进内存；重复上传时同名覆盖，并清掉同标识的
// 历史归档（压缩格式变化时落盘名不同：images.tar ↔ images.tar.gz）。
func (s *StoreService) storeOfflineArchiveFiles(spec *StoreAppSpec, configData []byte, archivePath, storeName string) error {
	pkgDir := s.storeOfflinePkgDir(spec.Ident)
	if err := os.MkdirAll(pkgDir, 0o750); err != nil {
		return fmt.Errorf(`创建离线安装包目录失败: %v`, err)
	}
	final := filepath.Join(pkgDir, storeName)
	if err := os.Rename(archivePath, final); err != nil {
		return fmt.Errorf(`保存主应用包失败: %v`, err)
	}
	storeOfflineRemoveSiblingArchives(pkgDir, storeName)
	if err := os.WriteFile(filepath.Join(pkgDir, storeOfflineConfigName), configData, 0o640); err != nil { // #nosec G306 -- 离线安装包配置需随包分发并被安装流程读取，0640 为分发口径
		return fmt.Errorf(`保存配置文件失败: %v`, err)
	}
	return nil
}

// offlineInvalid 构造包装了 berrors.ErrInvalidInput 的校验错误（handler 转 400）
func offlineInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", berrors.ErrInvalidInput, fmt.Sprintf(format, args...))
}

// checkOfflineIdentConflict 检查 ident 与既有商店应用 / 安装记录的冲突，
// 以**警告**形式放行（覆盖安装）：安装记录按 ident 唯一覆盖写入，compose
// 项目名取工作目录末段（= ident），同名容器随之重建；在线应用卸载后随时可
// 从原仓库重装切回。同标识的离线包重复上传即替换归档与应用记录（升级路径）。
func (s *StoreService) checkOfflineIdentConflict(ident string) ([]string, error) {
	var warnings []string
	rows, err := storeapprepo.New().List(&storedata.AppQueryRequest{Ident: &ident})
	if err != nil {
		return nil, fmt.Errorf(`查询应用记录失败: %v`, err)
	}
	hasOffline := false
	hasRepoApp := false
	for _, app := range rows {
		if strings.Compare(app.RepoKey, StoreOfflineRepoKey) == 0 {
			hasOffline = true
			continue
		}
		hasRepoApp = true
	}
	if hasRepoApp {
		warnings = append(warnings, fmt.Sprintf(
			`应用标识 %s 已存在于商店仓库：安装该离线包将覆盖其安装记录（卸载后可从原仓库重新安装切回在线版本）`, ident))
	}
	if hasOffline {
		warnings = append(warnings, `已存在同标识的离线安装包：本次上传将替换其归档与应用记录`)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err != nil && !errors.Is(err, berrors.ErrNotFound) {
		return nil, fmt.Errorf(`查询安装记录失败: %v`, err)
	}
	if err == nil && installed != nil {
		warnings = append(warnings, fmt.Sprintf(
			`应用 %s 已安装（当前版本 %s，来源 %s）：重新安装该离线包将覆盖现有安装，请按安装向导确认端口 / 挂载与变量配置`,
			ident, installed.Version, installed.RepoKey))
	}
	return warnings, nil
}

// offlineSpecToModel 把离线上传的配置转换为落库模型（仓库键固定 __offline__）
func (s *StoreService) offlineSpecToModel(spec *StoreAppSpec) *storedata.App {
	now := util.ToUint(time.Now().Unix())
	return &storedata.App{
		RepoKey:      StoreOfflineRepoKey,
		LastAppURL:   `offline`,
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
		UpdatedAt:    now,
		Channel:      DefaultStoreChannel(spec).Name,
		Channels:     wrapStoreList(storeChannelNames(spec.Channels)),
		Arch:         wrapStoreList(spec.Arch),
		Spec:         string(spec.Raw),
		File:         storeOfflineConfigName,
	}
}

// offlineAppID 按 (仓库键, 标识) 取回应用记录 ID（upsert 不返回主键，重新查询）
func (s *StoreService) offlineAppID(ident string) (uint, error) {
	key := StoreOfflineRepoKey
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{
		RepoKey: &key, Ident: &ident,
	})
	if err != nil {
		return 0, fmt.Errorf(`读取离线应用记录失败: %v`, err)
	}
	return app.Id, nil
}
