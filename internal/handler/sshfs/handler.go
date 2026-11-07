// Package sshfs SSHFS 挂载管理域 gin 路由处理（REST）。
package sshfs

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/response"
	sshfssvc "cnb.cool/liumou178/GoPanel/internal/service/sshfs"

	sshfs "cnb.cool/liuyi178/sshfs-go/sdk"
)

// Handler SSHFS 挂载管理路由处理器。
type Handler struct {
	svc *sshfssvc.Service
}

// New 创建处理器。
func New() *Handler { return &Handler{svc: sshfssvc.Svc} }

// Register 注册路由（挂在 /sshfs 组下）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/mounts`, h.List)
	g.POST(`/mounts`, h.Create)
	g.PUT(`/mounts/:id`, h.Update)
	g.DELETE(`/mounts/:id`, h.Delete)
	g.POST(`/mounts/:id/check`, h.Check)
	g.POST(`/mounts/:id/mount`, h.Mount)
	g.POST(`/mounts/:id/unmount`, h.Unmount)
	g.GET(`/tools`, h.Tools)
}

// parseID 路径参数转 uint（非法即 400）
func parseID(c *gin.Context) (uint, bool) {
	id, ok := params.ID(c, "id")
	if !ok {
		return 0, false
	}
	return uint(id), true
}

// List 挂载配置列表（Status 已与本机真实挂载状态对齐，Reason 为最近结论）。
//
// @Summary SSHFS 挂载列表
// @Description 全部 SSHFS 挂载配置及运行状态 / 原因（开机检查未挂载的原因在此展示）
// @Tags sshfs
// @Produce json
// @Success 200 {object} response.Body{data=sshfsdata.MountListResult} "操作成功"
// @Router /sshfs/mounts [get]
func (h *Handler) List(c *gin.Context) {
	list, err := h.svc.List()
	if err != nil {
		response.ServerError(c, "读取 SSHFS 挂载列表失败: "+err.Error())
		return
	}
	if list == nil {
		list = []*sshfsdata.Mount{}
	}
	response.OK(c, sshfsdata.MountListResult{List: list, Total: len(list)})
}

// Create 新增挂载配置。
//
// @Summary 新增 SSHFS 挂载配置
// @Description 保存挂载配置（支持免密 / 私钥 / 密码认证；密码经面板密钥体系加密落库）
// @Tags sshfs
// @Accept json
// @Produce json
// @Param body body sshfsdata.UpsertRequest true "挂载配置"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误或挂载点冲突"
// @Router /sshfs/mounts [post]
func (h *Handler) Create(c *gin.Context) {
	var req sshfsdata.UpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	m, err := h.svc.Create(&req)
	if err != nil {
		respondErr(c, err, "新增 SSHFS 挂载配置失败")
		return
	}
	response.OK(c, m)
}

// Update 更新挂载配置。
//
// @Summary 更新 SSHFS 挂载配置
// @Description 更新挂载配置（密码留空保留原密文；运行状态不变）
// @Tags sshfs
// @Accept json
// @Produce json
// @Param id path int true "配置ID"
// @Param body body sshfsdata.UpsertRequest true "挂载配置"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误或挂载点冲突"
// @Failure 404 {object} response.Body "配置不存在"
// @Router /sshfs/mounts/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	id, okID := parseID(c)
	if !okID {
		return
	}
	var req sshfsdata.UpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	m, err := h.svc.Update(id, &req)
	if err != nil {
		respondErr(c, err, "更新 SSHFS 挂载配置失败")
		return
	}
	response.OK(c, m)
}

// Delete 删除挂载配置（已挂载时拒绝，提示先卸载）。
//
// @Summary 删除 SSHFS 挂载配置
// @Description 删除挂载配置；挂载点处于挂载状态时拒绝（先卸载再删除）
// @Tags sshfs
// @Produce json
// @Param id path int true "配置ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "配置不存在或已挂载"
// @Router /sshfs/mounts/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	id, okID := parseID(c)
	if !okID {
		return
	}
	if err := h.svc.Delete(id); err != nil {
		respondErr(c, err, "删除 SSHFS 挂载配置失败")
		return
	}
	response.OK(c, nil)
}

// Check 执行检查（不挂载），结论落库。
//
// @Summary 检查 SSHFS 挂载配置
// @Description 分步检查（本机工具 / 主机连通 / 认证 / 远程目录 / 挂载点），结论落库不挂载；
// @Description 返回 {mount, steps}：steps 为分步明细原文（含命令原始输出）
// @Tags sshfs
// @Produce json
// @Param id path int true "配置ID"
// @Success 200 {object} response.Body "操作成功（data 为 {mount, steps}）"
// @Failure 404 {object} response.Body "配置不存在"
// @Router /sshfs/mounts/{id}/check [post]
func (h *Handler) Check(c *gin.Context) {
	id, okID := parseID(c)
	if !okID {
		return
	}
	m, res, err := h.svc.Check(c.Request.Context(), id)
	if err != nil {
		respondErr(c, err, "SSHFS 检查失败")
		return
	}
	response.OK(c, gin.H{`mount`: m, `steps`: res.Steps})
}

// Mount 挂载（先检查：主机不通 / 远程目录不存在等直接失败并落库原因）。
//
// @Summary 挂载 SSHFS
// @Description 检查通过后执行 sshfs 挂载；检查不过（含远程目录不存在）不挂载并落库原因
// @Tags sshfs
// @Produce json
// @Param id path int true "配置ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "检查未通过或挂载失败（原因见响应与列表）"
// @Failure 404 {object} response.Body "配置不存在"
// @Router /sshfs/mounts/{id}/mount [post]
func (h *Handler) Mount(c *gin.Context) {
	id, okID := parseID(c)
	if !okID {
		return
	}
	m, err := h.svc.Mount(c.Request.Context(), id)
	if err != nil {
		// 结论已落库（列表可见原因），响应给出 400 与原因
		respondErr(c, err, "SSHFS 挂载失败")
		return
	}
	response.OK(c, m)
}

// Unmount 卸载并落库结论。
//
// @Summary 卸载 SSHFS
// @Description 卸载本地挂载点并落库结论
// @Tags sshfs
// @Produce json
// @Param id path int true "配置ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "卸载失败（原因见响应与列表）"
// @Failure 404 {object} response.Body "配置不存在"
// @Router /sshfs/mounts/{id}/unmount [post]
func (h *Handler) Unmount(c *gin.Context) {
	id, okID := parseID(c)
	if !okID {
		return
	}
	m, err := h.svc.Unmount(id)
	if err != nil {
		// 卸载失败结论同样已落库（状态保持 mounted + 失败原因）
		respondErr(c, err, "SSHFS 卸载失败")
		return
	}
	response.OK(c, m)
}

// Tools 本机依赖工具可用性（前端据此提示安装）。
//
// @Summary SSHFS 依赖工具探测
// @Description sshfs / fusermount / sshpass / ssh / /dev/fuse 可用性
// @Tags sshfs
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /sshfs/tools [get]
func (h *Handler) Tools(c *gin.Context) {
	response.OK(c, sshfs.Tools())
}

// respondErr 统一错误响应：404 / 400 / 500
func respondErr(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, "SSHFS 挂载配置不存在")
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, fallback+": "+err.Error())
	}
}
