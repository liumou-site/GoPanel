// Package upstream 上游域 gin 路由处理。
//
// 迁移自 backend/handler/upstream.go：路由改为 REST 风格，
// 与旧接口路径的语义一一对应（列表/详情/增删改/节点 CRUD/手动扫描）。
package upstream

import (
	"errors"

	upstreamdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upstream"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	upsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/upstream"
)

// Handler 上游域路由处理器。
type Handler struct {
	svc *upsvc.Service // 上游业务服务（上游 CRUD/节点管理/可用性扫描）
}

// New 创建上游域处理器。
func New(svc *upsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(``, h.Add)
	g.GET(`/all`, h.All)
	g.GET(`/scan`, h.Scan)
	// 批量导入 / 导出与导入模板（CSV）
	g.GET(`/export`, h.Export)
	g.GET(`/import_template`, h.ImportTemplate)
	g.POST(`/import`, h.Import)
	g.POST(`/check`, h.CheckAll)
	g.POST(`/:id/check`, h.Check)
	g.GET(`/:id`, h.Get)
	g.PUT(`/:id`, h.Edit)
	g.DELETE(`/:id`, h.Delete)
	// 后端节点资源（全局资产，上游经绑定关系引用）
	g.GET(`/nodes`, h.NodeList)
	g.POST(`/nodes`, h.NodeAdd)
	// 节点批量导入 / 导出与导入模板（CSV）；须在 /nodes/:nodeID 之前注册
	g.GET(`/nodes/export`, h.NodeExport)
	g.GET(`/nodes/import_template`, h.NodeImportTemplate)
	g.POST(`/nodes/import`, h.NodeImport)
	g.POST(`/nodes/:nodeID/check`, h.NodeCheck)
	g.PUT(`/nodes/:nodeID`, h.NodeEdit)
	g.DELETE(`/nodes/:nodeID`, h.NodeDelete)
}

// Index 分页查询上游列表。
//
// @Summary 上游列表
// @Description 分页查询上游（upstream）配置
// @Tags upstream
// @Produce json
// @Param name query string false "上游名称"
// @Param status query string false "状态(enabled/disabled)"
// @Param online query string false "在线状态(on/off)"
// @Param protocol query string false "协议(http/https/tcp)"
// @Param node query string false "后端节点地址/名称模糊匹配"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListEnvelope "操作成功"
// @Router /upstream [get]
func (h *Handler) Index(c *gin.Context) {
	req := &upstreamdata.QueryRequest{
		Name:     strPtr(c.Query("name")),
		Status:   strPtr(c.Query("status")),
		Online:   strPtr(c.Query("online")),
		Protocol: strPtr(c.Query("protocol")),
		LikeName: c.Query("like_name"),
		LikeNode: c.Query("node"),
		Page:     atoi(c, "page"),
		Size:     atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.List(req)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询上游列表失败")
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: req.Page, Size: req.Size})
}

// All 获取所有启用的上游（下拉选择）。
//
// @Summary 全部上游
// @Description 返回全部上游配置（不分页），供下拉选择使用
// @Tags upstream
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/all [get]
func (h *Handler) All(c *gin.Context) {
	rows, err := h.svc.ListEnabled()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询上游列表失败")
		return
	}
	response.OK(c, rows)
}

// Scan 手动触发上游健康检测（旧接口别名，等价 POST /upstream/check）。
//
// @Summary 扫描上游
// @Description 探测已配置上游节点的可用性并落库（历史别名接口，推荐用 POST /upstream/check）
// @Tags upstream
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/scan [post]
func (h *Handler) Scan(c *gin.Context) {
	h.CheckAll(c)
}

// Get 查询单个上游（含节点）。
//
// @Summary 上游详情
// @Description 按 ID 查询上游配置及其节点
// @Tags upstream
// @Produce json
// @Param id path int true "上游ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Failure 404 {object} response.Body "上游不存在"
// @Router /upstream/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	up, err := h.svc.Get(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "上游不存在")
			return
		}
		response.ServerError(c, "查询上游失败")
		return
	}
	response.OK(c, up)
}

// Add 新增上游（含节点）。
//
// @Summary 新增上游
// @Description 创建上游配置
// @Tags upstream
// @Accept json
// @Produce json
// @Param body body upstreamdata.Upstream true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream [post]
func (h *Handler) Add(c *gin.Context) {
	var payload upstreamdata.SaveInput
	if err := c.ShouldBindJSON(&payload); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, err := h.svc.Create(&payload)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "上游名称不能为空")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "上游名称已存在")
		default:
			response.ServerError(c, "新增上游失败")
		}
		return
	}
	response.OK(c, upstreamdata.CreateResult{Uuid: uuid})
}
