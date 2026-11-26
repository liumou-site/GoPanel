// mirror.go 镜像加速路由处理：自动获取可用加速源 + 一键应用。
//
// 契约对齐前端 frontend/management/src/api/container.ts：
//
//	GET  /manager/container/mirror_sources         加速源列表 + 面板/系统当前配置
//	POST /manager/container/mirror_sources_refresh 强制刷新加速源（忽略缓存）
//	POST /manager/container/mirror_panel           应用为面板加速（KV 镜像站，立即生效）
//	POST /manager/container/mirror_system          应用为系统加速（daemon.json + 安全重启）
package container

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// MirrorSourcesView 加速源查询结果（源列表 + 两种加速的当前配置）。
type MirrorSourcesView struct {
	*containersvc.MirrorSourcesResult
	// PanelMirror 面板加速当前镜像站（主机[:端口]，空表示未启用）
	PanelMirror string `json:"panel_mirror"`
	// SystemMirrors 系统加速当前 daemon.json registry-mirrors（读失败时为 nil）
	SystemMirrors []string `json:"system_mirrors"`
	// PullStrategy 面板拉取策略：parallel（并行竞速，默认）/ serial（串行兜底）
	PullStrategy string `json:"pull_strategy"`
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
// 上游失败时**照样返回 200 + 原始响应**：列表为空、raw_error 说明原因、
// raw_response 就是上游回的那坨原文。前端据此原样展示「上游说了什么」，
// 而不是只拿到一句「500 拉取加速源失败」——那句话既不完整也不可复现。
//
// @Summary 镜像加速源与当前配置
// @Description 返回自动获取的可用镜像加速源列表（含获取时间）与面板加速（panel_mirror）、系统加速（system_mirrors）的当前配置；同时带上游原始响应（raw_response）与原始错误（raw_error）
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功（上游失败时 raw_error / raw_response 说明原因）"
// @Router /manager/container/mirror_sources [get]
func (h *Handler) MirrorSources(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(false)
	if result == nil {
		response.ServerError(c, err.Error())
		return
	}
	view := &MirrorSourcesView{
		MirrorSourcesResult: result,
		PanelMirror:         containersettings.ImageMirrorGet().Mirror,
		PullStrategy:        containersettings.PullStrategyGet().Strategy,
	}
	if cfg, gerr := h.svc.GetDaemonConfig(); gerr == nil {
		view.SystemMirrors = cfg.RegistryMirrors
	}
	response.OK(c, view)
}

// MirrorSourcesRefresh 强制刷新加速源列表。
//
// 与查询一致：上游失败也返回 200 + 原始响应（raw_error / raw_response），
// 由前端原样展示；接口本身（面板请求上游这个动作）是成功的。
//
// @Summary 刷新镜像加速源
// @Description 忽略缓存直接请求上游并刷新 KV 缓存，返回最新列表与获取时间；失败时 raw_error / raw_response 带上游原始返回
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功（上游失败时 raw_error / raw_response 说明原因）"
// @Router /manager/container/mirror_sources_refresh [post]
func (h *Handler) MirrorSourcesRefresh(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(true)
	if result == nil {
		response.ServerError(c, err.Error())
		return
	}
	response.OK(c, result)
}

// MirrorPanelApply 应用为面板加速（立即生效，不动 Docker 守护进程）。
//
// @Summary 应用为面板加速
// @Description 把指定加速地址写入面板镜像站（KV system.docker_image_mirror），面板发起的镜像拉取自动拼接该地址；留空清除
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "镜像站地址不合法"
// @Router /manager/container/mirror_panel [post]
func (h *Handler) MirrorPanelApply(c *gin.Context) {
	req := &MirrorPanelApplyRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	cfg, err := containersettings.ImageMirrorSave(req.Mirror)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 镜像站变了：旧的版本 tag 缓存对应切换前的取数链路，立即失效
	storesvc.InvalidateVersionTagCache()
	response.OK(c, cfg)
}

// MirrorSystemApply 应用为系统加速：写入 daemon.json registry-mirrors 并安全重启 Docker。
//
// @Summary 应用为系统加速
// @Description 仅更新 daemon.json 的 registry-mirrors（不触碰其他配置项）后安全重启 Docker 生效；confirm 需逐字输入「确认重启」
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "重启结果（status: success / restored / failed / precheck_failed）"
// @Failure 400 {object} response.Body "参数错误 / 加速地址不合法 / 确认文案不匹配"
// @Router /manager/container/mirror_system [post]
func (h *Handler) MirrorSystemApply(c *gin.Context) {
	if !requireDockerOnly(c) {
		return
	}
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
