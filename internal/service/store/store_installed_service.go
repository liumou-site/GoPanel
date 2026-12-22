package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// ListInstalled 查询已安装应用（出参为视图：附带应用描述信息与运行状态）。
// docker 类型的运行状态与端口来自容器探测，binary 类型的运行状态来自
// systemctl、端口来自应用描述声明。
//
// 顺序：仓储层按可落库条件粗筛（关键字 / 分类 / 类型 / 作者）→ 实时探测补运行状态
// 与可升级标记 → 按探测结果精筛（运行状态 / 仅可升级）→ 排序 → 分页。
// 排序与分页必须排在过滤之后：先切页再筛，被筛掉的行会白占页容量，
// 页码与总数都会失真（应用市场列表踩过同一个坑，见 Apps 的注释）。
func (s *StoreService) ListInstalled(query *storedata.InstalledQueryRequest) ([]*storedata.InstalledView, int64, error) {
	query.Normalize()
	// 只按「可落库条件」取行，不分页（分页在过滤排序之后做）
	rows, _, err := storeinstalledrepo.New().List(&storedata.InstalledQueryRequest{
		ID: query.ID, Ident: query.Ident, RepoKey: query.RepoKey,
		Keyword: query.Keyword, Category: query.Category,
		Type: query.Type, Author: query.Author,
		Page: 1, Size: installedScanLimit(),
	})
	if err != nil {
		return nil, 0, err
	}
	views := storedata.NewInstalledViews(rows)
	s.fillInstalledAppMeta(views)
	fillInstalledInstallTasks(views)
	for _, v := range views {
		v.WorkDirAbs = absStorePath(v.WorkDir)
	}
	fillInstalledEngines(views)
	fillInstalledRuntime(views, s.storePortTypeMaps())
	fillInstalledBinaryViews(views)
	views = filterInstalledView(views, query)
	fillInstalledProxyURLs(views)
	sortInstalledViews(views, query.Sort)
	total := int64(len(views))
	return pageInstalledViews(views, query.Page, query.Size), total, nil
}

// installedScanLimit 单次扫描的已安装记录上限。
// 已安装应用是「一台机器上真正装了几个」，量级远小于商店应用，
// 一次取回内存筛选足够了；仓库层分页在这里没有意义（筛掉的行会占页容量）。
func installedScanLimit() int { return 2000 }

// UninstallStore 卸载应用：按部署形态分派——
// docker 类型由面板原生执行 docker compose down（停止并删除容器，不执行
// 应用脚本——规范已禁止脚本）；binary 类型先 systemctl disable --now
// （停服 + 取消开机自启）并删除软链接，再清理文件；package 类型停服后
// 调用 dpkg -r / rpm -e 卸载软件包，包自带 unit 由包管理器处理。
// DeleteVolumes 为 true 时追加 -v（docker）；默认保留数据卷（重装可还原）。
// DeleteImages 为 true 时 down 后删除 compose 声明的镜像（docker）。
// RemoveDir 为 true 时卸载成功后删除应用安装目录（含编排文件与数据，
// 目录必须位于面板工作目录内，服务端强制校验）；默认保留目录。
// 级联清理（均默认关闭，依赖方向决定勾选顺序：网站 → 上游 → 节点）：
// CleanupSites 删除关联网站、CleanupUpstreams 删除关联上游（仍绑未删网站的
// 自动保留）、CleanupNodes 删除关联后端节点（仍被上游占用的自动保留）。
// 卸载成功后删除安装记录（已卸载的应用不再出现在已安装列表，重装会重新建档）；
// 失败时记录状态置为 failed，留在列表里供重试或手工删除记录。
// Execute 为 false 时只返回动作预览与关联资源清单（供卸载对话框展示）。
func (s *StoreService) UninstallStore(p *storedata.UninstallParams) (*StoreUninstallResult, error) {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &p.ID})
	if err != nil {
		return nil, err
	}
	switch storeInstalledType(installed) {
	case StoreTypeBinary:
		return s.uninstallStoreBinary(installed, p)
	case StoreTypePackage:
		return s.uninstallStorePackage(installed, p)
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return nil, berrors.ErrInvalidInput
	}
	rel := gatherStoreUninstallRelated(installed.Ident)
	rel.databases = resolveStoreInstalledDBLinks(installed)
	res := &StoreUninstallResult{
		Sites:     rel.siteNames(),
		Upstreams: rel.upstreamNames(),
		Nodes:     rel.nodeNames(),
		Databases: rel.databases,
	}
	if !p.Execute {
		res.Logs = previewStoreUninstall(p, rel)
		return res, nil
	}
	args := []string{`down`}
	if p.DeleteVolumes {
		args = append(args, `-v`)
	}
	logs, err := runStoreCompose(storeComposeTimeout, installed.WorkDir, args...)
	if err != nil {
		logs = joinStoreLogs(logs)
		if statusErr := storeinstalledrepo.New().UpdateStatus(p.ID, `failed`, logs); statusErr != nil {
			logger.Warn(`写入卸载失败状态失败`, zap.Uint(`id`, p.ID), zap.String(`ident`, installed.Ident), zap.Error(statusErr))
		}
		logger.Error(`卸载商店应用失败`,
			zap.String(`ident`, installed.Ident),
			zap.String(`work_dir`, installed.WorkDir),
			zap.String(`output`, truncateStoreOutput(logs)),
			zap.Error(err),
		)
		res.Logs = logs
		return res, composeErrWithOutput(err, logs)
	}
	// 级联清理关联网站 / 上游 / 后端节点（按依赖顺序，单项失败不阻断）
	logs = joinStoreLogs(append([]string{logs}, cleanupStoreRelated(installed.Ident, p, rel)...)...)
	if p.DeleteImages {
		logs = joinStoreLogs(logs, removeStoreImages(installed.WorkDir))
	}
	if p.RemoveDir {
		// 应用目录删除：目录必须位于面板工作目录内（服务端强制校验），
		// 删除失败仅记日志——容器已清理、安装记录已删除，目录可手工清理
		if !util.WithinPanelWorkDir(installed.WorkDir) {
			logger.Warn(`应用目录不在面板工作目录内，跳过目录删除`,
				zap.String(`ident`, installed.Ident), zap.String(`work_dir`, installed.WorkDir))
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录 %s 不在面板工作目录内，已保留`, installed.WorkDir))
		} else if err := os.RemoveAll(installed.WorkDir); err != nil {
			logger.Warn(`应用目录删除失败`,
				zap.String(`ident`, installed.Ident), zap.String(`work_dir`, installed.WorkDir), zap.Error(err))
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录删除失败：%v（可手工清理 %s）`, err, installed.WorkDir))
		} else {
			logs = joinStoreLogs(logs, fmt.Sprintf(`已删除应用目录 %s`, installed.WorkDir))
		}
	}
	if err := storeinstalledrepo.New().Delete(p.ID); err != nil {
		logger.Warn(`卸载成功但删除安装记录失败`,
			zap.Uint(`id`, p.ID), zap.String(`ident`, installed.Ident), zap.Error(err))
	}
	logger.Info(`卸载商店应用成功`,
		zap.String(`ident`, installed.Ident),
		zap.String(`work_dir`, installed.WorkDir),
		zap.String(`output`, truncateStoreOutput(logs)),
	)
	res.Logs = logs
	return res, nil
}

// RemoveInstalled 删除安装记录（不清理磁盘文件）
func (s *StoreService) RemoveInstalled(id uint) error {
	if _, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id}); err != nil {
		return err
	}
	return storeinstalledrepo.New().Delete(id)
} // repositorySetStoreInstalled 记录安装/升级结果
func repositorySetStoreInstalled(appID uint, result *StoreInstallResult, operator string) error {
	installedAt := result.InstalledAt
	if installedAt == 0 {
		installedAt = util.ToUint(time.Now().Unix())
	}
	record := &storedata.Installed{
		Ident:         result.Ident,
		AppName:       result.Ident,
		Version:       result.Version,
		Type:          result.Type,
		WorkDir:       result.WorkDir,
		EnvFile:       result.EnvFile,
		Vars:          strings.Join(result.Vars, "\n"),
		Status:        storeInstalledStatus(result),
		Logs:          result.Logs,
		InstalledBy:   operator,
		InstalledAt:   installedAt,
		AIAccountUuid: result.AIAccountUuid,
		AIModel:       result.AIModel,
		Databases:     storedata.MarshalInstalledDBLinks(result.DBLinks),
	}
	if app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &appID}); err == nil {
		record.AppName = app.Name
		record.RepoKey = app.RepoKey
		record.Category = app.Category
		record.Summary = app.Summary
		record.Author = app.Author
	}
	return storeinstalledrepo.New().Upsert(record)
}

// storeInstalledStatus 记录安装结果状态：安装任务刚创建时为 installing（列表显示
// 「安装中」）；编排文件被手工编辑过时加 edited 后缀
func storeInstalledStatus(result *StoreInstallResult) string {
	if result.InstallTask {
		return taskdata.InstallTaskRunning
	}
	if result.Edited {
		return `installed:edited`
	}
	return `installed`
}

// ReadInstalledCompose 读取已安装应用的编排文件内容（用于详情展示）
func (s *StoreService) ReadInstalledCompose(workDir string) (string, error) {
	file := filepath.Join(workDir, `compose.yaml`)
	// #nosec G304 -- 路径为应用工作目录内的固定 compose 文件名
	data, err := os.ReadFile(file)
	if err != nil {
		return ``, err
	}
	return string(data), nil
}

// StoreApplyForm 安装/升级表单（handler 层解析请求后传入，避免 service 依赖 HTTP 上下文）
type StoreApplyForm struct {
	Ident       string            `json:"ident"`        // 应用标识
	Type        string            `json:"type"`         // 部署类型：docker / binary（空=取应用主类型；多类型应用安装时必须指定）
	Channel     string            `json:"channel"`      // 版本类型（渠道）
	Version     string            `json:"version"`      // 选定的平台版本 tag（空 = 平台最新 tag，不可用时回退应用注册版本，见 resolveStoreAppVersion）
	Values      map[string]string `json:"values"`       // 用户填写的变量值
	Execute     bool              `json:"execute"`      // 是否真正执行安装（false=仅 dry-run 预览）
	AutoStart   bool              `json:"auto_start"`   // 是否安装后自动启动
	InstalledBy string            `json:"installed_by"` // 执行安装的用户名
	// Compose 安装向导第二步手工编辑后的编排文件内容（空=按模板渲染）
	Compose string `json:"compose"`
	// Databases 数据库关联信息（多组写法，条目按声明组下标带 index）
	Databases []StoreApplyDatabase `json:"databases"`
	// CustomOptions 用户标记为「自定义取值」的参数键（select 脱离枚举，如自定义版本标签）
	CustomOptions []string `json:"custom_options"`
	// ExtraEnv 自定义环境变量（并入 .env 与编排 environment）
	ExtraEnv []StoreEnvVar `json:"extra_env"`
	// Mounts 挂载配置：宿主机路径以 spec 默认值回填、允许修改；容器路径只读；支持新增
	// 额外挂载并设置属主 / 属组（面板创建目录并 chown，创建目录使用 mkdir -p 语义）
	Mounts []StoreApplyMount `json:"mounts"`
	// Ports 安装端口与防火墙开放选项（按应用 [[ports]] 声明渲染，逐行选择是否放行）
	Ports []StoreApplyPort `json:"ports"`
	// PermissionsConfirmed 用户是否已确认应用声明的特殊权限（存在 [permissions] 声明时必填 true）
	PermissionsConfirmed bool `json:"permissions_confirmed"`
	// Network 安装向导选择的容器网络（空 = 引擎默认网络，见 StoreApplyRequest.Network）
	Network string `json:"network"`
}

// ToRequest 转换为内部安装请求
func (f *StoreApplyForm) ToRequest() *StoreApplyRequest {
	values, aiUuid, aiModel := NormalizeAIRequest(f.Values)
	return &StoreApplyRequest{
		Ident:                f.Ident,
		Type:                 f.Type,
		Channel:              f.Channel,
		Version:              f.Version,
		Values:               values,
		AIAccountUuid:        aiUuid,
		AIModel:              aiModel,
		Execute:              f.Execute,
		AutoStart:            f.AutoStart,
		InstalledBy:          f.InstalledBy,
		ComposeOverride:      f.Compose,
		Databases:            f.Databases,
		CustomOptions:        f.CustomOptions,
		ExtraEnv:             f.ExtraEnv,
		Mounts:               f.Mounts,
		Ports:                f.Ports,
		PermissionsConfirmed: f.PermissionsConfirmed,
		Network:              f.Network,
	}
}
