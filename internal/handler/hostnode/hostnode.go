// Package hostnode 主机节点域 gin 路由处理。
//
// 迁移自 backend/handler/hostnode.go：REST 风格，
// 语义与旧接口一一对应（列表/新增/编辑/删除/探测）。
package hostnode

import (
	"errors"
	"strings"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	"cnb.cool/liuyi178/library/response"
)

// Handler 主机节点域路由处理器。
type Handler struct {
	svc *hostnodesvc.Service // 主机节点业务服务（节点 CRUD/连通性探测）
}

// New 创建主机节点处理器。
func New(svc *hostnodesvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
//
// 注意：这里**没有**新增节点、也没有重置凭据的入口——
//   - 节点记录只能由「子节点发起申请 → 管理员同意」产生（见 join.go）；
//   - API Key 由主节点在同意时下发，不可手动修改/重置，只能删除节点使其失效。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	// 接入申请：列表 + 同意 / 拒绝（静态段优先于 :id）
	g.GET(`/applies`, h.Applies)
	g.POST(`/applies/:id/approve`, h.Approve)
	g.POST(`/applies/:id/reject`, h.Reject)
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
// @Success 200 {object} response.ListResponse "操作成功"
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
		httperr.Failure(c, "查询主机节点失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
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
// @Success 200 {object} response.Response "操作成功"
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
		httperr.Failure(c, "更新主机节点失败", err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// Get 查询单个节点。
//
// @Summary 主机节点详情
// @Description 按 ID 查询主机节点
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 404 {object} response.Response "节点不存在"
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
		httperr.Failure(c, "查询主机节点失败", err)
		return
	}
	response.Success(c, "操作成功", node)
}

// Delete 删除主机节点。
//
// @Summary 删除主机节点
// @Description 按 ID 删除主机节点
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Response "操作成功"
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
		httperr.Failure(c, "删除主机节点失败", err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// Check 立即探测节点在线状态。
//
// @Summary 检测主机节点连通性
// @Description 按 ID 检测节点连通性，返回探测后的真实状态（online/offline）；网络不可达、节点拒绝令牌或非 200 一律记为 offline
// @Tags hostnode
// @Produce json
// @Param id path int true "节点ID"
// @Success 200 {object} response.Response "操作成功"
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
		httperr.Failure(c, "检测主机节点失败", err)
		return
	}
	// 探到在线就顺手补采一个性能样本（异步，不拖慢这次响应）：
	// 刚接入或刚重启的节点，用户点一次「检查」即可让监控曲线立刻有点可看，
	// 不必干等下一个采样周期。
	if strings.EqualFold(status, hostnodedata.StatusOnline) {
		h.svc.SampleAsync(uuid)
	}
	response.Success(c, "操作成功", hostnodedata.StatusResult{Status: status})
}

func strPtr(s string) *string { return &s }

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
