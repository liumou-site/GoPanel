// desktop_setup.go 远程桌面「一键快捷配置」路由：预检计划 + 创建后台任务 + 适配脚本下载。
//
// 与读操作同域、同登录态：plan 只做探测与命令口径展示（供确认弹窗），
// setup 才真正落地安装任务；两者都需 root + 面板内嵌适配脚本可运行的环境
// （有 apt-get / dnf / yum / zypper / pacman 之一 + bash，setup 内二次校验）。
// 安装动作即内嵌的多发行版适配脚本（落盘 bash 执行，见 setup_cmd.go）；
// script/:kind 仍保留脚本原文下载（离线环境从面板取脚本拷到目标宿主机手动
// 执行），嵌入见 scripts/embed.go。
package desktop

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
	"cnb.cool/liumou178/GoPanel/scripts"
	"cnb.cool/liuyi178/library/response"
)

// RegisterSetup 注册快捷配置路由（需登录）。
func (h *Handler) RegisterSetup(g *gin.RouterGroup) {
	g.GET(`setup/plan`, h.SetupPlan)
	g.POST(`setup`, h.Setup)
	g.GET(`setup/script/:kind`, h.SetupScript)
}

// SetupPlan 一键配置预检（确认弹窗拉取计划用）。
//
// @Summary 远程桌面一键配置预检
// @Description 返回环境判定（root / 包管理器 / bash）、各依赖组件已装情况、将执行的适配脚本调用口径与风险提示；guacd 由应用商店的 guacd 应用提供（组件带 store_ident，缺失时引导前往商店安装），仅做探测，不修改系统
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /desktop/setup/plan [get]
func (h *Handler) SetupPlan(c *gin.Context) {
	response.Success(c, "操作成功", desktopsvc.SetupPlanNow(desktopdata.SetupRequest{}))
}

// Setup 创建一键配置后台任务。
//
// @Summary 创建远程桌面一键配置任务
// @Description 创建执行内嵌桌面适配脚本（多发行版装包：X11 桌面 / x11vnc）、校验 guacd（应用商店提供，缺失则任务报错并引导安装）、启用系统服务并写入 [desktop] 配置的后台任务，返回任务 ID 供实时日志轮询
// @Tags desktop
// @Accept json
// @Produce json
// @Param body body desktopdata.SetupRequest false "可选：force 强制重装"
// @Success 200 {object} response.Response "操作成功（含 task_id 与计划）"
// @Failure 400 {object} response.Response "当前环境不支持快捷配置"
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
	response.Success(c, "操作成功", desktopdata.SetupTaskResult{TaskID: taskID, Plan: *plan})
}

// SetupScript 下载桌面适配脚本（kind：x11 / wayland）。
//
// @Summary 下载远程桌面适配脚本
// @Description 返回一键安装适配脚本原文（X11 会话 / Wayland 会话各一份，多发行版自适应）；脚本以 go:embed 随二进制交付（scripts/embed.go），离线环境可从面板直接取脚本再拷到目标宿主机执行
// @Tags desktop
// @Produce text/plain
// @Param kind path string true "脚本类型：x11 / wayland"
// @Success 200 {string} string "脚本原文（附件下载）"
// @Failure 404 {object} response.Response "未知脚本类型"
// @Router /desktop/setup/script/{kind} [get]
func (h *Handler) SetupScript(c *gin.Context) {
	name, content, err := scripts.SetupScript(c.Param(`kind`))
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	c.Header(`Content-Disposition`,
		`attachment; filename="`+name+`"; filename*=UTF-8''`+url.PathEscape(name))
	c.Data(http.StatusOK, `text/x-shellscript; charset=utf-8`, []byte(content))
}
