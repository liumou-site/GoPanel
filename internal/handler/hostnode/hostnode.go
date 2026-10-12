// Package hostnode 主机节点域 gin 路由处理。
//
// 迁移自 backend/handler/hostnode.go：REST 风格，
// 语义与旧接口一一对应（列表/新增/编辑/删除/探测/推送）。
package hostnode

import (
	"errors"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	hostnodesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/hostnode"
)

// Handler 主机节点域路由处理器。
type Handler struct {
	svc *hostnodesvc.Service // 主机节点业务服务（节点 CRUD/连通性探测/配置推送）
}

// New 创建主机节点处理器。
func New(svc *hostnodesvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(``, h.Add)
	g.GET(`/:id`, h.Get)
	g.PUT(`/:id`, h.Edit)
	g.DELETE(`/:id`, h.Delete)
	g.POST(`/:id/check`, h.Check)
	g.POST(`/:id/push`, h.Push)
}

// Index 分页查询节点列表。
//
// @Summary 主机节点列表
// @Description 分页查询分布式主机节点，支持按名称筛选
// @Tags hostnode
// @Produce json
// @Param name query string false "节点名称"
// @Param status query string false "在线状态(online/offline/unknown)"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListEnvelope "操作成功"
// @Router /hostnode [get]
func (h *Handler) Index(c *gin.Context) {
	req := &hostnodedata.QueryRequest{
		Name:   strPtr(c.Query("name")),
		Status: strPtr(c.Query("status")),
		Page:   atoi(c, "page"),
		Size:   atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.List(req)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询主机节点失败")
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: req.Page, Size: req.Size})
}

// Add 新增主机节点。
//
// @Summary 新增主机节点
// @Description 新增分布式主机节点
// @Tags hostnode
// @Accept json
// @Produce json
// @Param body body hostnodedata.CreateInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode [post]
func (h *Handler) Add(c *gin.Context) {
	in := &hostnodedata.CreateInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	switch uuid, err := h.svc.Create(in); {
	case err == nil:
		response.OK(c, hostnodedata.CreateResult{Uuid: uuid})
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "名称、地址与令牌均不能为空")
	case errors.Is(err, berrors.ErrConflict):
		response.BadRequest(c, "节点名称已存在")
	default:
		response.ServerError(c, "新增主机节点失败")
	}
}

// Edit 编辑主机节点。
//
// @Summary 编辑主机节点
// @Description 按 ID 更新主机节点
// @Tags hostnode
// @Accept json
// @Produce json
// @Param id path int true "节点ID"
// @Param body body hostnodedata.UpdateInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	in := &hostnodedata.UpdateInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Update(uuid, in); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		response.ServerError(c, "更新主机节点失败")
		return
	}
	response.OK(c, nil)
}

// Get 查询单个节点。
//
// @Summary 主机节点详情
// @Description 按 ID 查询主机节点
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Failure 404 {object} response.Body "节点不存在"
// @Router /hostnode/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	node, err := h.svc.Get(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		response.ServerError(c, "查询主机节点失败")
		return
	}
	response.OK(c, node)
}

// Delete 删除主机节点。
//
// @Summary 删除主机节点
// @Description 按 ID 删除主机节点
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(uuid); err != nil {
		response.ServerError(c, "删除主机节点失败")
		return
	}
	response.OK(c, nil)
}

// Check 立即探测节点在线状态。
//
// @Summary 检测主机节点连通性
// @Description 按 ID 检测节点连通性与运行状态
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/{id}/check [post]
func (h *Handler) Check(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Check(uuid); err != nil {
		response.OK(c, hostnodedata.StatusResult{Status: "offline"})
		return
	}
	response.OK(c, hostnodedata.StatusResult{Status: "online"})
}

// Push 推送配置文件到节点 agent。
//
// @Summary 推送配置到主机节点
// @Description 按 ID 把当前配置推送到目标节点
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/{id}/push [post]
func (h *Handler) Push(c *gin.Context) {
	var push hostnodesvc.AgentConfigPush
	if err := c.ShouldBindJSON(&push); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.PushConfig(uuid, push); err != nil {
		response.Error(c, 502, err.Error())
		return
	}
	response.OK(c, nil)
}

func strPtr(s string) *string { return &s }

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
