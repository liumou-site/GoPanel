// desktop_setup.go 远程桌面「一键快捷配置」路由：预检计划 + 创建后台任务。
//
// 与读操作同域、同登录态：plan 只做探测与命令清单展示（供确认弹窗），
// setup 才真正落地安装任务；两者都需 root + Debian/Ubuntu（setup 内二次校验）。
package desktop

import (
	"github.com/gin-gonic/gin"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	"cnb.cool/liumou178/GoPanel/internal/response"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
)

// RegisterSetup 注册快捷配置路由（需登录）。
func (h *Handler) RegisterSetup(g *gin.RouterGroup) {
	g.GET(`setup/plan`, h.SetupPlan)
	g.POST(`setup`, h.Setup)
}

// SetupPlan 一键配置预检（确认弹窗拉取计划用）。
//
// @Summary 远程桌面一键配置预检
// @Description 返回发行版判定、root 状态、各依赖组件已装情况、将执行的命令清单与风险提示；guacd 由应用商店的 guacd 应用提供（组件带 store_ident，缺失时引导前往商店安装），仅做探测，不修改系统
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /desktop/setup/plan [get]
func (h *Handler) SetupPlan(c *gin.Context) {
	response.OK(c, desktopsvc.SetupPlanNow(desktopdata.SetupRequest{}))
}

// Setup 创建一键配置后台任务。
//
// @Summary 创建远程桌面一键配置任务
// @Description 创建 apt 安装 X11 桌面 / x11vnc、校验 guacd（应用商店提供，缺失则任务报错并引导安装）、启用系统服务并写入 [desktop] 配置的后台任务，返回任务 ID 供实时日志轮询
// @Tags desktop
// @Accept json
// @Produce json
// @Param body body desktopdata.SetupRequest false "可选：force 强制重装"
// @Success 200 {object} response.Body "操作成功（含 task_id 与计划）"
// @Failure 400 {object} response.Body "当前环境不支持快捷配置"
// @Router /desktop/setup [post]
func (h *Handler) Setup(c *gin.Context) {
	var req desktopdata.SetupRequest
	_ = c.ShouldBindJSON(&req)
	plan := desktopsvc.SetupPlanNow(req)
	if !plan.Supported {
		response.BadRequest(c, plan.Reason)
		return
	}
	taskID, err := desktopsvc.CreateSetupTask(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, desktopdata.SetupTaskResult{TaskID: taskID, Plan: *plan})
}
