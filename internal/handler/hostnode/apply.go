// apply.go 节点接入申请的会话内管理端点（主节点管理员操作）。
//
// 与 join.go 的区别：这里挂在会话登录的 /api/hostnode 下，是管理员审批；
// join.go 挂在 agent 前缀上，供还没被批准的节点自己提交与轮询。
package hostnode

import (
	"errors"
	"io"

	"github.com/gin-gonic/gin"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	"cnb.cool/liuyi178/library/response"
)

// Applies 接入申请列表（可按状态筛选）。
//
// @Summary 节点接入申请列表
// @Description 子节点主动发起的接入申请；status 为空时返回全部，按创建时间倒序
// @Tags hostnode
// @Produce json
// @Param status query string false "状态筛选(pending/approved/rejected)"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /hostnode/applies [get]
func (h *Handler) Applies(c *gin.Context) {
	q := &hostnodedata.ApplyQuery{
		Status: c.Query(`status`),
		Page:   atoi(c, `page`),
		Size:   atoi(c, `size`),
	}
	q.Normalize()
	rows, total, err := h.svc.Applies(q)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询接入申请失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: q.Page, PageSize: q.Size}))
}

// Approve 同意接入申请：创建节点并下发与该节点 UUID 绑定的专属 API Key。
//
// @Summary 同意节点接入
// @Description 审批通过后创建节点记录并生成专属 API Key（明文只回传给发起申请的节点）
// @Tags hostnode
// @Produce json
// @Param id path string true "申请ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /hostnode/applies/{id}/approve [post]
func (h *Handler) Approve(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	result, err := h.svc.Approve(uuid)
	if err != nil {
		switch {
		case errors.Is(err, hostnodesvc.ErrChildNode):
			response.ErrorResponse(c, 403, err.Error())
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "接入申请不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "申请信息不完整，无法创建节点")
		default:
			_ = c.Error(err)
			response.BadRequest(c, err.Error())
		}
		return
	}
	response.Success(c, "操作成功", result)
}

// Reject 拒绝接入申请（备注会回传给申请方展示）。
//
// @Summary 拒绝节点接入
// @Tags hostnode
// @Accept json
// @Produce json
// @Param id path string true "申请ID"
// @Param body body hostnodedata.RejectInput false "拒绝原因"
// @Success 200 {object} response.Response "操作成功"
// @Router /hostnode/applies/{id}/reject [post]
func (h *Handler) Reject(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	in := &hostnodedata.RejectInput{}
	// 请求体可选：不带 body 时按「无原因」处理
	if err := c.ShouldBindJSON(in); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Reject(uuid, in.Remark); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "接入申请不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
