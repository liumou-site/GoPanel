// container_events.go 引擎最近事件接口。
package container

import (
	"errors"
	"strconv"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// ContainerEvents 返回指定引擎最近一小时的容器/镜像/网络事件。
//
// @Summary 引擎最近事件
// @Description 读取 Docker Engine 最近一小时事件，按时间倒序返回
// @Tags container
// @Produce json
// @Param engine query string false "引擎类型"
// @Param endpoint query string false "引擎端点，留空为当前默认引擎"
// @Param limit query int false "最多返回条数（默认 50，上限 200）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/events [get]
func (h *Handler) ContainerEvents(c *gin.Context) {
	limit := 50
	if raw := c.Query("limit"); raw != `` {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	items, err := h.svc.ListContainerEvents(c.Query("engine"), c.Query("endpoint"), limit)
	if err != nil {
		var disabled *containerdata.FeatureDisabledError
		if errors.As(err, &disabled) {
			response.BadRequest(c, disabled.Error())
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", items)
}
