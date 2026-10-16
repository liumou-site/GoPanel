// Package hostnode 主机节点域 gin 路由处理。
//
// 迁移自 backend/handler/hostnode.go：REST 风格，
// 语义与旧接口一一对应（列表/新增/编辑/删除/探测/推送）。
package hostnode

import (
	"errors"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"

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
	g.GET(`/:id/metrics`, h.Metrics)
	g.GET(`/:id/upgrade`, h.UpgradeStatus)
	g.POST(`/:id/upgrade`, h.Upgrade)
	// 批量端点用静态段 upgrade：gin 同层支持静态与参数段共存，静态优先匹配，
	// 因此 /hostnode/upgrade 不会被 :id 吃掉
	g.POST(`/upgrade/check`, h.UpgradeCheckAll)
	g.POST(`/upgrade`, h.UpgradeBatch)
	g.POST(`/:id/push`, h.Push)
	g.POST(`/:id/token`, h.ResetToken)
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

// Add 新增主机节点（令牌由主节点签发，随响应一次性返回）。
//
// @Summary 新增主机节点
// @Description 新增分布式主机节点；节点接入令牌由主节点生成，仅在本次响应中返回一次
// @Tags hostnode
// @Accept json
// @Produce json
// @Param body body hostnodedata.CreateInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode [post]
func (h *Handler) Add(c *gin.Context) {
	in := &hostnodedata.CreateInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch result, err := h.svc.Create(in); {
	case err == nil:
		response.OK(c, result)
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "名称与地址不能为空")
	case errors.Is(err, berrors.ErrConflict):
		response.BadRequest(c, "节点名称已存在")
	default:
		response.ServerError(c, "新增主机节点失败")
	}
}

// ResetToken 重新签发节点接入令牌（明文只返回一次）。
//
// @Summary 重置节点令牌
// @Description 重新签发指定节点的接入令牌；重置后子节点需重新粘贴新令牌
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/{id}/token [post]
func (h *Handler) ResetToken(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	token, err := h.svc.ResetToken(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		response.ServerError(c, "重置节点令牌失败")
		return
	}
	response.OK(c, hostnodedata.TokenResult{Token: token})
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
		_ = c.Error(err)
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
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		_ = c.Error(err)
		response.ServerError(c, "删除主机节点失败")
		return
	}
	response.OK(c, nil)
}

// Check 立即探测节点在线状态。
//
// @Summary 检测主机节点连通性
// @Description 按 ID 检测节点连通性，返回探测后的真实状态（online/offline）；网络不可达、节点拒绝令牌或非 200 一律记为 offline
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
	status, err := h.svc.Check(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		_ = c.Error(err)
		response.ServerError(c, "检测主机节点失败")
		return
	}
	// 探到在线就顺手补采一个性能样本（异步，不拖慢这次响应）：
	// 刚接入或刚重启的节点，用户点一次「检查」即可让监控曲线立刻有点可看，
	// 不必干等下一个采样周期。
	if status == hostnodedata.StatusOnline {
		h.svc.SampleAsync(uuid)
	}
	response.OK(c, hostnodedata.StatusResult{Status: status})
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
	var push nodeagentdata.ConfigPush
	if err := c.ShouldBindJSON(&push); err != nil {
		_ = c.Error(err)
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
