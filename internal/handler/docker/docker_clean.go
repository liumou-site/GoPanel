// 镜像清理接口。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
)

// ImageClean 清理候选查询与批量删除。
//
// @Summary 镜像清理候选
// @Description 按模式返回可清理镜像（untagged 未标签 / unused 未使用）
// @Tags docker
// @Produce json
// @Param mode query string true "untagged 或 unused"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/image_clean [get]
func (h *Handler) ImageClean(c *gin.Context) {
	mode := c.Query("mode")
	if mode != dockersvc.ImageCleanUntagged && mode != dockersvc.ImageCleanUnused {
		response.BadRequest(c, "mode 参数不合法")
		return
	}
	rows, err := h.svc.ListCleanImages(mode)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询可清理镜像失败")
		return
	}
	response.OK(c, rows)
}

// CleanRequest 批量清理请求体。
type CleanRequest struct {
	IDs []string `json:"ids"` // 待删除镜像 ID 列表
}

// ImageCleanSubmit 批量清理镜像。
//
// @Summary 批量清理镜像
// @Description 按 ID 列表批量删除镜像
// @Tags docker
// @Accept json
// @Produce json
// @Param body body CleanRequest true "待删除镜像 ID 列表"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/image_clean [post]
func (h *Handler) ImageCleanSubmit(c *gin.Context) {
	var p CleanRequest
	if err := c.ShouldBindJSON(&p); err != nil {
		response.BadRequest(c, "请求参数不合法")
		return
	}
	if len(p.IDs) == 0 {
		response.BadRequest(c, "请选择要清理的镜像")
		return
	}
	res, err := h.svc.CleanImages(p.IDs)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "清理镜像失败")
		return
	}
	response.OK(c, res)
}
