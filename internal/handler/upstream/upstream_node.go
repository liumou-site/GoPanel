// upstream_node.go：上游编辑/删除与后端节点资源 CRUD handler。
// 节点是全局基础资源（独立于上游），上游编辑以绑定列表引用节点；
// 从 upstream.go 拆出以满足 checkline 单文件行数上限；注解与函数同文件迁移。
package upstream

import (
	"errors"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// Edit 编辑上游（重建节点绑定）。
//
// @Summary 编辑上游
// @Description 按 ID 更新上游配置（bindings 为整体重建的节点绑定列表）
// @Tags upstream
// @Accept json
// @Produce json
// @Param id path int true "上游ID"
// @Param body body upstreamdata.SaveInput true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /upstream/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	var payload upstreamdata.SaveInput
	if err := c.ShouldBindJSON(&payload); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Update(uuid, &payload); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "上游不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "请求无效（名称必填，且至少绑定一个存在的后端节点）")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "上游名称已存在")
		default:
			httperr.Failure(c, "更新上游失败", err)
		}
		return
	}
	response.Success(c, "操作成功", nil)
}

// Delete 删除上游（解除绑定）。
//
// @Summary 删除上游
// @Description 按 ID 删除上游配置（绑定的后端节点是全局资源，不随删除）
// @Tags upstream
// @Produce json
// @Param id path int true "上游ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /upstream/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	unbound, err := h.svc.Delete(uuid)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "删除上游失败", err)
		return
	}
	response.Success(c, "操作成功", upstreamdata.DeleteResult{Unbound: unbound})
}

// NodeList 分页查询后端节点资源。
//
// @Summary 后端节点列表
// @Description 分页查询后端节点资源（全局资产，可被多个上游绑定复用）
// @Tags upstream
// @Produce json
// @Param like_name query string false "节点名称模糊匹配"
// @Param address query string false "节点地址模糊匹配"
// @Param status query string false "状态(enabled/disabled)"
// @Param online query string false "在线状态(on/off)"
// @Param protocol query string false "节点协议(http/https/tcp/grpc)"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /upstream/nodes [get]
func (h *Handler) NodeList(c *gin.Context) {
	req := &upstreamdata.NodeQueryRequest{
		Status:      strPtr(c.Query("status")),
		Online:      strPtr(c.Query("online")),
		Protocol:    strPtr(c.Query("protocol")),
		LikeName:    c.Query("like_name"),
		LikeAddress: c.Query("address"),
		Page:        atoi(c, "page"),
		Size:        atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.Nodes(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询后端节点失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// NodeAdd 新增后端节点资源。
//
// @Summary 新增后端节点
// @Description 创建后端节点资源（名称唯一、地址必填；创建后可在上游中绑定）
// @Tags upstream
// @Accept json
// @Produce json
// @Param body body upstreamdata.NodeInput true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /upstream/nodes [post]
func (h *Handler) NodeAdd(c *gin.Context) {
	var payload upstreamdata.NodeInput
	if err := c.ShouldBindJSON(&payload); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, err := h.svc.NodeCreate(&payload)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "节点名称与地址为必填项")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "节点名称已存在")
		default:
			httperr.Failure(c, "新增后端节点失败", err)
		}
		return
	}
	response.Success(c, "操作成功", upstreamdata.NodeCreateResult{Uuid: uuid})
}

// NodeEdit 编辑后端节点资源。
//
// @Summary 编辑后端节点
// @Description 按节点 ID 更新节点资源（所有绑定该节点的上游同步生效）
// @Tags upstream
// @Accept json
// @Produce json
// @Param nodeID path int true "节点ID"
// @Param body body upstreamdata.NodeInput true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /upstream/nodes/{nodeID} [put]
func (h *Handler) NodeEdit(c *gin.Context) {
	uuid, ok := params.Uuid(c, "nodeID")
	if !ok {
		return
	}
	var payload upstreamdata.NodeInput
	if err := c.ShouldBindJSON(&payload); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.NodeUpdate(uuid, &payload); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "节点不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "节点名称与地址为必填项")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "节点名称已存在")
		default:
			httperr.Failure(c, "更新后端节点失败", err)
		}
		return
	}
	response.Success(c, "操作成功", nil)
}

// NodeDelete 删除后端节点资源。
//
// @Summary 删除后端节点
// @Description 按节点 ID 删除节点资源（被上游绑定时拒绝删除）
// @Tags upstream
// @Produce json
// @Param nodeID path int true "节点ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "节点已被上游绑定"
// @Router /upstream/nodes/{nodeID} [delete]
func (h *Handler) NodeDelete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "nodeID")
	if !ok {
		return
	}
	if err := h.svc.NodeDelete(uuid); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "节点不存在")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "节点已被上游绑定，请先在上游中解除绑定后再删除")
		default:
			httperr.Failure(c, "删除后端节点失败", err)
		}
		return
	}
	response.Success(c, "操作成功", nil)
}
