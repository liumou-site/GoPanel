// container_heal.go 容器健康自愈策略路由。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// ContainerHealPolicyGet 读取容器自愈策略。
//
// @Summary 读取容器自愈策略
// @Tags container
// @Produce json
// @Param id query string true "容器 ID"
// @Param endpoint query string false "目标引擎端点"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_heal_policy [get]
func (h *Handler) ContainerHealPolicyGet(c *gin.Context) {
	id := strings.TrimSpace(c.Query(`id`))
	if id == `` {
		response.BadRequest(c, `容器 ID 不能为空`)
		return
	}
	policy, err := h.svc.GetContainerHealPolicy(id, c.Query(`endpoint`))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", policy)
}

// ContainerHealPolicySave 保存容器自愈策略。
//
// @Summary 保存容器自愈策略
// @Description 开启后每 30 秒巡检一次，unhealthy 自动重启；窗口内超过次数上限停止重启
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.ContainerHealPolicy true "容器 ID、开关、重启上限与统计窗口"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_heal_policy [post]
func (h *Handler) ContainerHealPolicySave(c *gin.Context) {
	var req containerdata.ContainerHealPolicy
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	policy, err := h.svc.SetContainerHealPolicy(req)
	if err != nil {
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", policy)
}
