// egress.go 容器主动出站隔离开关。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// ContainerEgressRequest 出站隔离开关请求。
type ContainerEgressRequest struct {
	ID      string `json:"id" binding:"required"` // 容器 ID 或名称
	Enabled bool   `json:"enabled"`               // true=禁止主动出站；false=恢复
}

// ContainerEgress 开启/关闭容器主动出站隔离。
//
// @Summary 容器主动出站隔离
// @Description 只阻断容器主动发起的新连接（conntrack NEW），不影响外部访问容器映射端口；支持 Docker、Kiri、Podman、nerdctl、LXC 本地容器
// @Tags container
// @Accept json
// @Produce json
// @Param body body ContainerEgressRequest true "容器标识与开关"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_egress [post]
func (h *Handler) ContainerEgress(c *gin.Context) {
	var req ContainerEgressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数错误: "+err.Error())
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if strings.Compare(req.ID, ``) == 0 {
		response.BadRequest(c, "id 不能为空")
		return
	}
	status, err := h.svc.SetContainerEgress(req.ID, req.Enabled)
	if err != nil {
		_ = c.Error(err)
		if errors.Is(err, containersvc.ErrEgressUnsupported) {
			response.BadRequest(c, err.Error())
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", status)
}
