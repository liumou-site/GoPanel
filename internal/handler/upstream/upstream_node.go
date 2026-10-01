// upstream_node.go：上游与节点的编辑/删除 handler。
// 从 upstream.go 拆出以满足 checkline 单文件行数上限；注解与函数同文件迁移。
package upstream

import (
	"errors"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/handler/params"
	"cnb.cool/liumou.site/GoPanel/internal/response"
)

// Edit 编辑上游（重建节点）。
//
// @Summary 编辑上游
// @Description 按 ID 更新上游配置
// @Tags upstream
// @Accept json
// @Produce json
// @Param id path int true "上游ID"
// @Param body body upstreamdata.Upstream true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	var payload upstreamdata.SaveInput
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Update(id, &payload); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "上游不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "上游名称不能为空")
		case errors.Is(err, berrors.ErrConflict):
			response.BadRequest(c, "上游名称已存在")
		default:
			response.ServerError(c, "更新上游失败")
		}
		return
	}
	response.OK(c, nil)
}

// Delete 删除上游（解除绑定）。
//
// @Summary 删除上游
// @Description 按 ID 删除上游配置
// @Tags upstream
// @Produce json
// @Param id path int true "上游ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	unbound, err := h.svc.Delete(id)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "删除上游失败")
		return
	}
	response.OK(c, upstreamdata.DeleteResult{Unbound: unbound})
}

// NodeIndex 上游节点列表。
//
// @Summary 上游节点列表
// @Description 查询指定上游下的节点列表
// @Tags upstream
// @Produce json
// @Param id path int true "上游ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/{id}/nodes [get]
func (h *Handler) NodeIndex(c *gin.Context) {
	upstreamID, upOK := params.ID(c, "id")
	if !upOK {
		return
	}
	if upstreamID == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	req := &upstreamdata.NodeQueryRequest{
		UpstreamID:  &upstreamID,
		Status:      strPtr(c.Query("status")),
		Online:      strPtr(c.Query("online")),
		LikeAddress: c.Query("address"),
		Page:        atoi(c, "page"),
		Size:        atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.Nodes(req)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "查询上游节点失败")
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: req.Page, Size: req.Size})
}

// NodeAdd 为上游添加后端节点。
//
// @Summary 新增上游节点
// @Description 为指定上游新增节点
// @Tags upstream
// @Accept json
// @Produce json
// @Param id path int true "上游ID"
// @Param body body upstreamdata.Node true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/{id}/nodes [post]
func (h *Handler) NodeAdd(c *gin.Context) {
	upstreamID, upOK := params.ID(c, "id")
	if !upOK {
		return
	}
	node := &upstreamdata.Node{UpstreamId: upstreamID}
	if err := c.ShouldBindJSON(node); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.NodeCreate(node); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "上游不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "节点地址不能为空")
		default:
			response.ServerError(c, "新增上游节点失败")
		}
		return
	}
	response.OK(c, upstreamdata.NodeCreateResult{ID: node.Id})
}

// NodeEdit 编辑后端节点。
//
// @Summary 编辑上游节点
// @Description 按节点 ID 更新上游节点
// @Tags upstream
// @Accept json
// @Produce json
// @Param nodeID path int true "节点ID"
// @Param body body upstreamdata.Node true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/nodes/{nodeID} [put]
func (h *Handler) NodeEdit(c *gin.Context) {
	id, ok := params.ID(c, "nodeID")
	if !ok {
		return
	}
	node := &upstreamdata.Node{}
	if err := c.ShouldBindJSON(node); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.NodeUpdate(id, node); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		response.ServerError(c, "更新上游节点失败")
		return
	}
	response.OK(c, nil)
}

// NodeDelete 删除后端节点。
//
// @Summary 删除上游节点
// @Description 按节点 ID 删除上游节点
// @Tags upstream
// @Produce json
// @Param nodeID path int true "节点ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /upstream/nodes/{nodeID} [delete]
func (h *Handler) NodeDelete(c *gin.Context) {
	id, ok := params.ID(c, "nodeID")
	if !ok {
		return
	}
	if err := h.svc.NodeDelete(id); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		response.ServerError(c, "删除上游节点失败")
		return
	}
	response.OK(c, nil)
}
