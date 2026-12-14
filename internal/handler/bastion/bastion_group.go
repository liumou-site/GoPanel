// bastion_group.go 堡垒机分组管理路由处理。
package bastion

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// GroupAdd 创建分组。
//
// @Summary 创建堡垒机分组
// @Description 新建主机分组（名称唯一，可先建空分组再挂主机）
// @Tags bastion
// @Accept json
// @Produce json
// @Param body body object true "分组名称" SchemaExample({"name":"生产环境"})
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/groups [post]
func (h *Handler) GroupAdd(c *gin.Context) {
	var in struct {
		Name string `json:"name" binding:"required"` // 分组名称
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误：请填写分组名称")
		return
	}
	item, err := bastion.BastionGroupCreate(strings.TrimSpace(in.Name))
	switch {
	case err == nil:
		response.Success(c, "操作成功", item)
	case errors.Is(err, bastion.ErrConflict),
		errors.Is(err, bastion.ErrInvalidInput):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, "创建分组失败: "+bastionError(err))
	}
}

// GroupEdit 重命名分组。
//
// @Summary 重命名堡垒机分组
// @Description 按 ID 重命名分组，组内主机分组同步更新
// @Tags bastion
// @Accept json
// @Produce json
// @Param id path int true "分组ID"
// @Param body body object true "新分组名称" SchemaExample({"name":"生产-线上"})
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/groups/{id} [put]
func (h *Handler) GroupEdit(c *gin.Context) {
	var in struct {
		Name string `json:"name" binding:"required"` // 分组新名称
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误：请填写分组名称")
		return
	}
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	item, err := bastion.BastionGroupRename(id, strings.TrimSpace(in.Name))
	switch {
	case err == nil:
		response.Success(c, "操作成功", item)
	case errors.Is(err, bastion.ErrNotFound):
		response.NotFound(c, bastionError(err))
	case errors.Is(err, bastion.ErrConflict),
		errors.Is(err, bastion.ErrInvalidInput):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, "重命名分组失败: "+bastionError(err))
	}
}

// GroupDelete 删除分组。
//
// @Summary 删除堡垒机分组
// @Description 按 ID 删除分组，组内主机保留且分组清空
// @Tags bastion
// @Produce json
// @Param id path int true "分组ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/groups/{id} [delete]
func (h *Handler) GroupDelete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := bastion.BastionGroupDelete(id); err != nil {
		if errors.Is(err, bastion.ErrNotFound) {
			response.NotFound(c, bastionError(err))
			return
		}
		response.ServerError(c, "删除分组失败: "+bastionError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}
