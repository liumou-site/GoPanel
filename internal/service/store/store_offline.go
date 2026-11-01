// store_offline.go 离线安装应用：上传「主应用包 + 专用配置文件」后复用既有安装链路。
//
// 离线安装包由两个文件组成：
//   - 主应用包（archive）：docker 应用为 `docker save` 导出的镜像归档
//     （.tar / .tar.gz，保存为 images.tar[.gz]）；binary 应用为可分发压缩包
//     （.tar.gz，保存为 app.tar.gz）；
//   - 专用配置文件（config）：与商店应用描述同规范的 app.toml（schema
//     gopanel.store/v1），顶层声明 ident / name / version / type 与应用内容
//     （docker 提供 compose 模板，binary 提供 [binary] 段）。
//
// 上传即校验：配置文件可解析、字段齐全、架构匹配、主应用包与类型一致
// （docker 校验镜像归档含 manifest.json 并解析出镜像清单；binary 校验压缩包
// 条目安全且声明的 binary_path 确实在包内）。校验通过后登记一条仓库键为
// __offline__ 的商店应用记录，前端即可进入既有的安装向导；安装任务的
// 「拉取镜像 / 下载归档」步骤按请求的离线标记改为「加载本地归档 /
// 解压离线安装包」，全程无需访问外网（见 store_task_images.go 与
// store_binary_task.go）。
//
// 归档单独存放在 data/store/offline/packages/<ident>/，与应用安装目录
// （data/store/__offline__/<ident>/）分离：重复上传新版本不会动已安装应用的
// 工作目录，重新安装 / 升级时任务步骤自行取用最新归档。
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
	storeOfflineConfigName          = `app.toml`        // 专用配置文件落盘名
	storeOfflineDockerArchiveName   = `images.tar`      // docker 镜像归档（未压缩）
	storeOfflineDockerArchiveGzName = `images.tar.gz`   // docker 镜像归档（gzip 压缩）
	storeOfflineBinaryArchiveName   = `app.tar.gz`      // 二进制应用压缩包
	// StoreOfflineMaxConfigBytes 专用配置文件大小上限（1 MiB）
	StoreOfflineMaxConfigBytes = 1 << 20
	// StoreOfflineMaxArchiveBytes 主应用包大小上限（2 GiB）
	StoreOfflineMaxArchiveBytes = 2 << 30
	storeOfflineImageLoadTimeout = 1800              // 离线镜像加载超时（秒，大归档可能数分钟）
	storeOfflineImageInspectTimeout = 30             // 镜像存在性探测超时（秒）
	storeOfflineStagingSubdir    = `offline/tmp`     // 上传暂存目录（相对商店工作根）
	storeOfflinePackagesSubdir   = `offline/packages` // 归档存放目录（相对商店工作根）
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
	Type     string   `json:"type"`             // 部署类型：docker / binary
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
	return app != nil && app.RepoKey == StoreOfflineRepoKey
}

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

// OfflineUpload 上传并校验离线安装包，校验通过后登记应用记录并返回结果。
// archivePath 为已落盘的临时文件绝对路径（handler 负责流式写入），
// archiveName 为原始文件名（用于判断压缩格式与归档类型）。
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
	// 基础字段：ident / version 必填；ident 必须是安全目录段
	if strings.TrimSpace(spec.Ident) == `` {
		return nil, offlineInvalid(`配置文件中缺少应用标识（顶层 ident）`)
	}
	if !storeOfflineIdentRe.MatchString(spec.Ident) {
		return nil, offlineInvalid(`应用标识 %q 不合法：以字母或数字开头，仅允许字母数字 . _ -，长度不超过 120（不能包含 / 或空格）`, spec.Ident)
	}
	if strings.TrimSpace(spec.Version) == `` {
		return nil, offlineInvalid(`配置文件中缺少版本号（顶层 version）`)
	}
	// 离线安装包只承载一种部署形态：单一类型；多类型声明无法决定归档格式
	if len(spec.Types) != 1 {
		return nil, offlineInvalid(`离线安装包仅支持单一部署类型（顶层 type = "docker" 或 "binary"），当前声明了 %s`, strings.Join(spec.Types, ` / `))
	}
	if err := CheckStoreArch(spec); err != nil {
		return nil, offlineInvalid(`%v`, err)
	}
	if err := s.checkOfflineIdentFree(spec.Ident); err != nil {
		return nil, err
	}
	// 主应用包与类型一致性的有效性校验 + 归档落盘名
	images, storeName, warnings, err := s.validateOfflineArchive(spec, archivePath, archiveName)
	if err != nil {
		return nil, err
	}
	// 登记应用记录（幂等 upsert：重复上传同一标识即更新为新版本）
	pkgDir := s.storeOfflinePkgDir(spec.Ident)
	if err := os.MkdirAll(pkgDir, 0o750); err != nil {
		return nil, fmt.Errorf(`创建离线安装包目录失败: %v`, err)
	}
	// 暂存目录与归档目录同属商店工作根（同一文件系统）：直接 rename 原子落位，
	// 大归档（上限 2 GiB）无需整读进内存；重复上传时同名覆盖。
	final := filepath.Join(pkgDir, storeName)
	if err := os.Rename(archivePath, final); err != nil {
		return nil, fmt.Errorf(`保存主应用包失败: %v`, err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, storeOfflineConfigName), configData, 0o640); err != nil {
		return nil, fmt.Errorf(`保存配置文件失败: %v`, err)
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

// offlineInvalid 构造包装了 berrors.ErrInvalidInput 的校验错误（handler 转 400）
func offlineInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", berrors.ErrInvalidInput, fmt.Sprintf(format, args...))
}

// checkOfflineIdentFree 确认 ident 不与既有应用记录 / 安装记录冲突：
// 已安装记录按 ident 唯一，若同一标识已存在商店应用或已安装版本，离线登记的
// 同标识版本会在安装时互相覆盖记录，校验阶段直接拒绝并提示修改标识。
func (s *StoreService) checkOfflineIdentFree(ident string) error {
	rows, err := storeapprepo.New().List(&storedata.AppQueryRequest{Ident: &ident})
	if err != nil {
		return fmt.Errorf(`查询应用记录失败: %v`, err)
	}
	for _, app := range rows {
		if app.RepoKey != StoreOfflineRepoKey {
			return offlineInvalid(`应用标识 %s 已存在于商店（仓库 %s），已安装记录按标识唯一，无法与离线版本共存；请修改配置文件中的 ident 后重新打包`, ident, app.RepoKey)
		}
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err == nil && installed != nil && installed.RepoKey != StoreOfflineRepoKey {
		return offlineInvalid(`应用标识 %s 已有来自「%s」的安装记录，请修改配置文件中的 ident 后重新打包`, ident, installed.RepoKey)
	}
	if err != nil && !errors.Is(err, berrors.ErrNotFound) {
		return fmt.Errorf(`查询安装记录失败: %v`, err)
	}
	return nil
}

// validateOfflineArchive 校验主应用包与类型一致，并决定归档落盘名。
// 返回：docker 镜像清单（binary 为空）、落盘文件名、附加警告、错误。
func (s *StoreService) validateOfflineArchive(spec *StoreAppSpec, archivePath, archiveName string) ([]string, string, []string, error) {
	name := strings.TrimSpace(archiveName)
	if name == `` {
		return nil, ``, nil, offlineInvalid(`主应用包文件名不能为空`)
	}
	switch spec.Type {
	case StoreTypeDocker:
		if strings.TrimSpace(spec.Compose) == `` {
			return nil, ``, nil, offlineInvalid(`docker 应用必须在配置文件中提供 compose 模板（顶层 compose）`)
		}
		// 注意归档此时仍在暂存目录（临时文件名不带扩展名），压缩格式必须按上传时的原始文件名判断
		images, warning, err := storeOfflineInspectDockerArchive(archivePath, name, spec.Ident)
		if err != nil {
			return nil, ``, nil, offlineInvalid(`主应用包校验失败：%v`, err)
		}
		storeName := storeOfflineDockerArchiveName
		if isStoreOfflineGzipName(name) {
			storeName = storeOfflineDockerArchiveGzName
		}
		warnings := []string{}
		if warning != `` {
			warnings = append(warnings, warning)
		}
		return images, storeName, warnings, nil
	case StoreTypeBinary:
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
	default:
		return nil, ``, nil, offlineInvalid(`不支持的应用类型 %q（仅支持 docker / binary）`, spec.Type)
	}
}

// isStoreOfflineGzipName 判断上传文件名是否为 gzip 压缩形态（.tar.gz / .tgz / .gz）
func isStoreOfflineGzipName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, `.gz`) || strings.HasSuffix(lower, `.tgz`)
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