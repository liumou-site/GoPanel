// Package automation 自动化部署域路由处理：runner-go 接入 + 应用自动更新设置。
package automation

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	runnereploysvc "cnb.cool/liumou178/GoPanel/internal/service/runnerdeploy"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// Handler 自动化部署路由处理器。
type Handler struct{}

// New 创建处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（挂在 /manager/settings 下，沿用系统设置权限域）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/runner-link`, h.RunnerLinkGet)
	g.POST(`/runner-link`, h.RunnerLinkSave)
	g.POST(`/runner-link/reset`, h.RunnerLinkReset)
	g.GET(`/store-auto-update`, h.StoreAutoUpdateGet)
	g.POST(`/store-auto-update`, h.StoreAutoUpdateSave)
	g.POST(`/store-auto-update/run`, h.StoreAutoUpdateRun)
}

// RunnerLinkGet 查询 runner-go 接入设置与状态。
func (h *Handler) RunnerLinkGet(c *gin.Context) {
	response.Success(c, `操作成功`, settingsdata.RunnerLinkResponse{
		Settings: runnereploysvc.LoadSettings(), Status: runnereploysvc.Svc.Status(),
	})
}

// RunnerLinkSave 保存 runner-go 接入设置并立即按新配置连接。
func (h *Handler) RunnerLinkSave(c *gin.Context) {
	req := &settingsdata.SaveRunnerLinkRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if _, err := runnereploysvc.SaveSettings(*req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	runnereploysvc.Svc.Restart()
	response.Success(c, `操作成功`, settingsdata.RunnerLinkResponse{
		Settings: runnereploysvc.LoadSettings(), Status: runnereploysvc.Svc.Status(),
	})
}

// RunnerLinkReset 清除节点令牌并使用一次性接入令牌重新注册。
func (h *Handler) RunnerLinkReset(c *gin.Context) {
	runnereploysvc.Svc.ResetLink()
	response.Success(c, `已重置接入状态并重新连接`, settingsdata.RunnerLinkResponse{
		Settings: runnereploysvc.LoadSettings(), Status: runnereploysvc.Svc.Status(),
	})
}

// StoreAutoUpdateGet 查询应用自动更新设置与最近一次运行记录。
func (h *Handler) StoreAutoUpdateGet(c *gin.Context) {
	response.Success(c, `操作成功`, settingsdata.StoreAutoUpdateResponse{
		Settings: storesvc.StoreSvc.StoreAutoUpdateSettings(),
		Record:   storesvc.StoreSvc.StoreAutoUpdateRecord(),
		Running:  storesvc.StoreSvc.StoreAutoUpdateRunning(),
	})
}

// StoreAutoUpdateSave 保存应用自动更新设置。
func (h *Handler) StoreAutoUpdateSave(c *gin.Context) {
	req := &settingsdata.SaveStoreAutoUpdateRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := storesvc.StoreSvc.SaveStoreAutoUpdateSettings(*req)
	if err != nil {
		_ = c.Error(err)
		httperr.Internal(c, err)
		return
	}
	response.Success(c, `操作成功`, cfg)
}

// StoreAutoUpdateRun 立即执行一次自动更新检查与升级。
func (h *Handler) StoreAutoUpdateRun(c *gin.Context) {
	taskID, err := storesvc.StoreSvc.RunStoreAutoUpdateTask(`manual`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, `已开始自动更新检查`, settingsdata.StoreAutoUpdateRunResponse{TaskID: taskID})
}
