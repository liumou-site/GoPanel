// Package bastion 堡垒机（受管 SSH 主机）域 gin 路由处理。
//
// 迁移自 backend/handler/bastion*.go：REST 风格，
// 语义与旧接口一一对应（概览/主机 CRUD/连通性/分组/安全码/导入导出）。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// Handler 堡垒机域路由处理器。
type Handler struct {
	svc *bastion.Service // 堡垒机业务服务（主机 CRUD/连通性/分组/安全码）
}

// New 创建堡垒机处理器。
func New(svc *bastion.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
//
// status 保持可达（只返回功能开关状态与开启指引，关闭时不读取主机清单），
// 其余接口全部经过 featureGuard，功能未开启时任何入口均不可用。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`status`, h.Status)
	guarded := g.Group(``, featureGuard())
	guarded.GET(`hosts`, h.HostIndex)
	guarded.POST(`hosts`, h.HostAdd)
	guarded.POST(`hosts/check`, h.HostCheckInput)
	guarded.PUT(`hosts/:id`, h.HostEdit)
	guarded.DELETE(`hosts/:id`, h.HostDelete)
	guarded.POST(`hosts/:id/check`, h.HostCheck)
	guarded.POST(`hosts/:id/connect`, h.HostConnect)
	guarded.GET(`hosts/:id/passphrase`, h.HostPassphrase)
	guarded.GET(`groups`, h.Groups)
	guarded.POST(`groups`, h.GroupAdd)
	guarded.PUT(`groups/:id`, h.GroupEdit)
	guarded.DELETE(`groups/:id`, h.GroupDelete)
	guarded.GET(`local-keys`, h.LocalKeys)
	guarded.GET(`security`, h.Security)
	guarded.POST(`security/verify`, h.SecurityVerify)
	guarded.POST(`security/set`, h.SecuritySet)
	guarded.POST(`security/toggle`, h.SecurityToggle)
	guarded.GET(`export`, h.Export)
	guarded.POST(`import`, h.Import)
	h.registerSessionRoutes(guarded)
	h.registerCommandRoutes(guarded)
	h.registerWatermarkRoutes(guarded)
}

// Status 堡垒机概览。
//
// @Summary 堡垒机状态
// @Description 返回堡垒机可用性、已托管主机数量与安全码防护开关
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/status [get]
func (h *Handler) Status(c *gin.Context) {
	view, err := bastion.BastionStatus()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取堡垒机概览失败", err)
		return
	}
	response.Success(c, "操作成功", view)
}

// HostIndex 受管主机列表。
//
// @Summary 堡垒机主机列表
// @Description 分页查询受管主机（凭据一律不回传明文）
// @Tags bastion
// @Produce json
// @Param keyword query string false "关键字"
// @Param group query string false "分组"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /bastion/hosts [get]
func (h *Handler) HostIndex(c *gin.Context) {
	groupUuid := c.Query("group_uuid")
	status := c.Query("status")
	req := &bastiondata.QueryRequest{
		GroupUuid: groupUuid,
		Status:    &status,
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Page:      atoi(c, "page"),
		Size:      atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := bastion.BastionHostList(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询主机列表失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// HostAdd 新增受管主机。
//
// @Summary 新增堡垒机主机
// @Description 新增受管主机（认证方式支持密码或密钥，凭据 AES-256-GCM 加密落库）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts [post]
func (h *Handler) HostAdd(c *gin.Context) {
	in := &bastion.HostInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := bastion.BastionHostCreate(in)
	switch {
	case err == nil:
		response.Success(c, "操作成功", view)
	case errors.Is(err, bastion.ErrConflict),
		errors.Is(err, bastion.ErrInvalidInput),
		errors.Is(err, bastion.ErrCredentialMissing):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, "新增主机失败: "+bastionError(err))
	}
}

// HostEdit 编辑受管主机。
//
// @Summary 编辑堡垒机主机
// @Description 按 ID 更新受管主机信息
// @Tags bastion
// @Produce json
// @Param id path int true "主机ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts/{id} [put]
func (h *Handler) HostEdit(c *gin.Context) {
	in := &bastion.HostInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := bastion.BastionHostUpdate(uuid, in)
	switch {
	case err == nil:
		response.Success(c, "操作成功", view)
	case errors.Is(err, bastion.ErrNotFound):
		response.NotFound(c, bastionError(err))
	case errors.Is(err, bastion.ErrConflict),
		errors.Is(err, bastion.ErrInvalidInput),
		errors.Is(err, bastion.ErrCredentialMissing):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, "更新主机失败: "+bastionError(err))
	}
}

// HostDelete 删除受管主机。
//
// @Summary 删除堡垒机主机
// @Description 按 ID 删除受管主机
// @Tags bastion
// @Produce json
// @Param id path int true "主机ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts/{id} [delete]
func (h *Handler) HostDelete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := bastion.BastionHostDelete(uuid); err != nil {
		if errors.Is(err, bastion.ErrNotFound) {
			response.NotFound(c, bastionError(err))
			return
		}
		response.ServerError(c, "删除主机失败: "+bastionError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// HostCheck 检测主机连通性（需通过安全码门禁）。
//
// @Summary 堡垒机主机连通性检测
// @Description 按 ID 使用托管凭据实际拨号 SSH 并执行探活命令，回写在线状态与失败原因
// @Tags bastion
// @Produce json
// @Param id path int true "主机ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts/{id}/check [post]
func (h *Handler) HostCheck(c *gin.Context) {
	if !h.requireGate(c) {
		return
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	result, err := bastion.BastionHostCheck(uuid)
	if err != nil {
		if errors.Is(err, bastion.ErrNotFound) {
			response.NotFound(c, bastionError(err))
			return
		}
		if errors.Is(err, bastion.ErrCredentialMissing) {
			response.BadRequest(c, bastionError(err))
			return
		}
		response.ErrorResponse(c, 502, "检测主机失败: "+bastionError(err))
		return
	}
	response.Success(c, "操作成功", result)
}

// HostPassphrase 读取主机已托管的私钥口令（解密回传，供前端复制）。
//
// @Summary 读取私钥口令
// @Description 解密回传主机已托管的私钥口令（AES-256-GCM 密文入库，仅此接口按需解密）；未设置时返回空串
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "主机不存在"
// @Router /bastion/hosts/{id}/passphrase [get]
func (h *Handler) HostPassphrase(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	pass, err := bastion.BastionHostPassphrase(uuid)
	if err != nil {
		if errors.Is(err, bastion.ErrNotFound) {
			response.NotFound(c, bastionError(err))
			return
		}
		response.BadRequest(c, bastionError(err))
		return
	}
	response.Success(c, "操作成功", bastiondata.HostPassphraseResponse{Passphrase: pass})
}

// Groups 主机分组列表。
//
// @Summary 堡垒机分组列表
// @Description 返回全部分组及其主机数
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/groups [get]
func (h *Handler) Groups(c *gin.Context) {
	groups, err := bastion.BastionGroupList()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取分组失败", err)
		return
	}
	response.Success(c, "操作成功", bastiondata.GroupListResult{List: groups})
}
