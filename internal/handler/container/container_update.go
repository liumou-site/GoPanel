// container_update.go 容器运行规格在线更新接口。
package container

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// ContainerUpdate 在线更新容器 CPU / 内存 / 重启策略。
//
// @Summary 在线更新容器规格
// @Description 只更新可热生效字段；端口、环境变量、挂载、网络需走重建流程
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.ContainerUpdateOptions true "运行规格"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_update [post]
func (h *Handler) ContainerUpdate(c *gin.Context) {
	var req containerdata.ContainerUpdateOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数不合法: "+err.Error())
		return
	}
	result, err := h.svc.UpdateContainer(req)
	if err != nil {
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}
