// docker_mirror.go 镜像加速路由处理：自动获取可用加速源 + 一键应用。
//
// 契约对齐前端 frontend/management/src/api/docker.ts：
//
//	GET  /manager/docker/mirror_sources         加速源列表 + 面板/系统当前配置
//	POST /manager/docker/mirror_sources_refresh 强制刷新加速源（忽略缓存）
//	POST /manager/docker/mirror_panel           应用为面板加速（KV 镜像站，立即生效）
//	POST /manager/docker/mirror_system          应用为系统加速（daemon.json + 安全重启）
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
	dockersettings "cnb.cool/liumou_site/Panel/GoPanel/internal/service/settings/docker"
)

// MirrorSourcesView 加速源查询结果（源列表 + 两种加速的当前配置）。
type MirrorSourcesView struct {
	*dockersvc.MirrorSourcesResult
	// PanelMirror 面板加速当前镜像站（主机[:端口]，空表示未启用）
	PanelMirror string `json:"panel_mirror"`
	// SystemMirrors 系统加速当前 daemon.json registry-mirrors（读失败时为 nil）
	SystemMirrors []string `json:"system_mirrors"`
}

// MirrorPanelApplyRequest 应用为面板加速的入参。
type MirrorPanelApplyRequest struct {
	// Mirror 加速地址（完整 URL 或 主机[:端口]，服务端归一化；留空清除）
	Mirror string `json:"mirror"`
}

// MirrorSystemApplyRequest 应用为系统加速的入参。
type MirrorSystemApplyRequest struct {
	// Mirrors 加速 URL 列表（留空表示清除系统镜像加速）
	Mirrors []string `json:"mirrors"`
	// Confirm 安全重启确认文案（逐字匹配「确认重启」）
	Confirm string `json:"confirm"`
}

// MirrorSources 查询镜像加速源与当前两种加速配置。
//
// @Summary 镜像加速源与当前配置
// @Description 返回自动获取的可用镜像加速源列表（含获取时间）与面板加速（panel_mirror）、系统加速（system_mirrors）的当前配置
// @Tags docker
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 502 {object} response.Body "拉取加速源失败且无缓存"
// @Router /manager/docker/mirror_sources [get]
func (h *Handler) MirrorSources(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(false)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	view := &MirrorSourcesView{
		MirrorSourcesResult: result,
		PanelMirror:         dockersettings.ImageMirrorGet().Mirror,
	}
	if cfg, gerr := h.svc.GetDaemonConfig(); gerr == nil {
		view.SystemMirrors = cfg.RegistryMirrors
	}
	response.OK(c, view)
}

// MirrorSourcesRefresh 强制刷新加速源列表。
//
// @Summary 刷新镜像加速源
// @Description 忽略缓存直接请求上游并刷新 KV 缓存，返回最新列表与获取时间
// @Tags docker
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 502 {object} response.Body "拉取加速源失败"
// @Router /manager/docker/mirror_sources_refresh [post]
func (h *Handler) MirrorSourcesRefresh(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(true)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.OK(c, result)
}

// MirrorPanelApply 应用为面板加速（立即生效，不动 Docker 守护进程）。
//
// @Summary 应用为面板加速
// @Description 把指定加速地址写入面板镜像站（KV system.docker_image_mirror），面板发起的镜像拉取自动拼接该地址；留空清除
// @Tags docker
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "镜像站地址不合法"
// @Router /manager/docker/mirror_panel [post]
func (h *Handler) MirrorPanelApply(c *gin.Context) {
	req := &MirrorPanelApplyRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	cfg, err := dockersettings.ImageMirrorSave(req.Mirror)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, cfg)
}

// MirrorSystemApply 应用为系统加速：写入 daemon.json registry-mirrors 并安全重启 Docker。
//
// @Summary 应用为系统加速
// @Description 仅更新 daemon.json 的 registry-mirrors（不触碰其他配置项）后安全重启 Docker 生效；confirm 需逐字输入「确认重启」
// @Tags docker
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "重启结果（status: success / restored / failed / precheck_failed）"
// @Failure 400 {object} response.Body "参数错误 / 加速地址不合法 / 确认文案不匹配"
// @Router /manager/docker/mirror_system [post]
func (h *Handler) MirrorSystemApply(c *gin.Context) {
	req := &MirrorSystemApplyRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.UpdateRegistryMirrors(req.Mirrors); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := h.svc.RestartDaemon(req.Confirm)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, result)
}
