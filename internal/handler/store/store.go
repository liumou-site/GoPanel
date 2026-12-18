// Package store 应用商店域 gin 路由处理。
//
// 迁移自 backend/handler/store_*.go：REST 风格，
// 语义与旧接口一一对应（仓库源 CRUD/同步、应用列表/详情/安装计划/安装、已安装列表/卸载）。
package store

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// Handler 应用商店域路由处理器。
type Handler struct {
	svc *storesvc.StoreService // 应用商店业务服务（仓库源/应用列表/安装卸载）
}

// New 创建应用商店处理器。
func New(svc *storesvc.StoreService) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`repos`, h.RepoIndex)
	g.POST(`repos`, h.RepoAdd)
	g.PUT(`repos/:id`, h.RepoEdit)
	g.DELETE(`repos/:id`, h.RepoDelete)
	g.POST(`repos/sync`, h.RepoSync)
	g.GET(`overview`, h.Overview)
	g.GET(`apps`, h.Apps)
	g.GET(`apps/:id`, h.AppDetail)
	g.GET(`apps/:id/tags`, h.AppTags)
	g.POST(`apps/:id/plan`, h.AppPlan)
	g.POST(`apps/:id/channel-image`, h.AppChannelImage)
	g.POST(`apps/:id/apply`, h.AppApply)
	// 离线安装：上传主应用包 + 专用配置文件并校验，通过后复用既有安装向导
	g.POST(`offline/upload`, h.StoreOfflineUpload)
	g.GET(`offline/apps`, h.StoreOfflineApps)
	g.DELETE(`offline/apps/:id`, h.StoreOfflineAppDelete)
	g.GET(`installed`, h.Installed)
	// 应用更新记录（手动更新 / 自动更新 / runner-go 部署）
	g.GET(`updates`, h.UpdateRecords)
	// 主动检测全部已安装应用更新（避开 /installed/:id 的动态段，防止路由冲突）
	g.POST(`installed-updates/check`, h.InstalledCheckUpdates)
	g.GET(`installed/:id`, h.InstalledDetail)
	g.GET(`installed/:id/logs`, h.InstalledLogs)
	g.GET(`installed/:id/env`, h.InstalledEnv)
	g.PUT(`installed/:id/env`, h.InstalledEnvSave)
	g.PUT(`installed/:id/ai-binding`, h.InstalledAIBinding)
	g.POST(`installed/:id/power`, h.InstalledPower)
	// 一键更新：保留安装时的自定义参数，只替换主程序（后台任务）
	g.POST(`installed/:id/upgrade`, h.InstalledUpgrade)
	// 更新预览：当前实际版本 / 目标 tag / 发布时间 / 发布通道 / 发布说明（只读）
	g.GET(`installed/:id/upgrade/preview`, h.InstalledUpgradePreview)
	g.POST(`installed/:id/uninstall`, h.InstalledUninstall)
	// 导出离线安装包：预览 + 单文件组合包下载（内含专用配置与主应用包，打包可能耗时较长）
	g.GET(`installed/:id/export/preview`, h.InstalledExportPreview)
	g.POST(`installed/:id/export/package`, h.InstalledExportPackage)
}

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}

// idOfQuery 解析可选查询参数 id（缺失返回 0，非法返回 0）。
func idOfQuery(c *gin.Context, name string) uint {
	v, ok := params.UintPtr(c, name)
	if !ok || v == nil {
		return 0
	}
	return *v
}
