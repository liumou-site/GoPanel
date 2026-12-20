// mirror.go 镜像加速路由处理：自动获取可用加速源 + 一键应用。
//
// 契约对齐前端 frontend/management/src/api/container.ts：
//
//	GET  /manager/container/mirror_sources         加速源列表 + 面板/系统当前配置
//	POST /manager/container/mirror_sources_refresh 强制刷新加速源（忽略缓存）
//	POST /manager/container/mirror_pool            保存镜像池（增删站点 / 恢复自动站点池）
//	POST /manager/container/mirror_system          应用为系统加速（daemon.json + 安全重启）
package container

import (
	"encoding/json"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// MirrorSourcesView 加速源查询结果（源列表 + 两种加速的当前配置）。
type MirrorSourcesView struct {
	*containersvc.MirrorSourcesResult
	// PanelMirrors 面板加速实际使用的镜像池（主机[:端口]，按拉取尝试顺序）：
	// 用户手动维护时严格按池内列表（可增删）；未手动配置时为「在线且免登录」
	// 的自动站点。并行竞速 / 串行兜底都按这份列表工作。
	PanelMirrors []string `json:"panel_mirrors"`
	// PanelMirrorAuto 面板加速未手动配置，当前镜像池全部来自自动挑选的
	// 「在线且免登录」站点（默认即用，用户无需先去列表里点「面板加速」）
	PanelMirrorAuto bool `json:"panel_mirror_auto"`
	// SystemMirrors 系统加速当前 daemon.json registry-mirrors（读失败时为 nil）
	SystemMirrors []string `json:"system_mirrors"`
	// PullStrategy 面板拉取策略：parallel（并行竞速，默认）/ serial（串行兜底）
	PullStrategy string `json:"pull_strategy"`
}

// MirrorPoolSaveRequest 保存面板加速镜像池的入参。
type MirrorPoolSaveRequest struct {
	// Mirrors 完整镜像池（主机[:端口] 列表，前端增删后提交；空数组表示拉取直连）。
	// 用指针区分「未提交」与「提交空数组」。
	Mirrors *[]string `json:"mirrors"`
	// Auto 恢复「在线且免登录」的自动站点池；与 Mirrors 互斥
	Auto bool `json:"auto"`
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
// @Description 返回自动获取的可用镜像加速源列表（含获取时间）与面板加速（panel_mirrors 镜像池 / panel_mirror_auto 是否自动）、系统加速（system_mirrors）的当前配置；同时带上游原始响应（raw_response）与原始错误（raw_error）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功（上游失败时 raw_error / raw_response 说明原因）"
// @Router /manager/container/mirror_sources [get]
func (h *Handler) MirrorSources(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(false)
	if result == nil {
		httperr.Internal(c, err)
		return
	}
	// 面板加速默认使用镜像池：未手动配置时由「在线且免登录」的自动站点组成，
	// 不用先去列表里点「面板加速」；并行竞速 / 串行兜底都按这份池工作。
	panelMirrors := containersvc.PanelPullMirrorsFrom(result.Items)
	view := &MirrorSourcesView{
		MirrorSourcesResult: result,
		PanelMirrors:        panelMirrors,
		PanelMirrorAuto:     !containersettings.ImageMirrorGet().Custom && len(panelMirrors) > 0,
		PullStrategy:        containersettings.PullStrategyGet().Strategy,
	}
	if cfg, gerr := h.svc.GetDaemonConfig(); gerr == nil {
		view.SystemMirrors = cfg.RegistryMirrors
	}
	response.Success(c, "操作成功", view)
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
// @Success 200 {object} response.Response "操作成功（上游失败时 raw_error / raw_response 说明原因）"
// @Router /manager/container/mirror_sources_refresh [post]
func (h *Handler) MirrorSourcesRefresh(c *gin.Context) {
	result, err := h.svc.FetchMirrorSources(true)
	if result == nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}

// MirrorPoolSave 保存面板加速镜像池（支持增删站点 / 恢复自动站点池）。
//
// @Summary 保存面板加速镜像池
// @Description 以完整列表覆盖面板加速镜像池（最多 3 个站点）；mirrors 为空数组表示清空（拉取直连）；auto=true 恢复在线免登录的自动站点池
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "镜像站地址不合法 / 超过池上限"
// @Router /manager/container/mirror_pool [post]
func (h *Handler) MirrorPoolSave(c *gin.Context) {
	req := &MirrorPoolSaveRequest{}
	dec := json.NewDecoder(c.Request.Body)
	// 拒绝未知字段：避免把旧字段 / 拼写错误静默忽略后误以为保存成功
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if req.Auto {
		if req.Mirrors != nil {
			response.BadRequest(c, `auto=true 时不能同时提交 mirrors`)
			return
		}
		cfg, err := containersettings.ImageMirrorResetPool()
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		storesvc.InvalidateVersionTagCache()
		response.Success(c, "操作成功", cfg)
		return
	}
	if req.Mirrors == nil {
		response.BadRequest(c, `缺少 mirrors（空数组表示清空镜像池）`)
		return
	}
	cfg, err := containersettings.ImageMirrorSavePool(*req.Mirrors)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 镜像池变了：旧的版本 tag 缓存对应切换前的取数链路，立即失效
	storesvc.InvalidateVersionTagCache()
	response.Success(c, "操作成功", cfg)
}

// MirrorSystemApply 应用为系统加速：写入 daemon.json registry-mirrors 并安全重启 Docker。
//
// @Summary 应用为系统加速
// @Description 仅更新 daemon.json 的 registry-mirrors（不触碰其他配置项）后安全重启 Docker 生效；confirm 需逐字输入「确认重启」
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "重启结果（status: success / restored / failed / precheck_failed）"
// @Failure 400 {object} response.Response "参数错误 / 加速地址不合法 / 确认文案不匹配"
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
	response.Success(c, "操作成功", result)
}
