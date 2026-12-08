// lxc_network.go LXC 引擎的网络视图接口：宿主机桥接口。
package container

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
)

// LxcBridges LXC 宿主机桥接口列表（网络页在 LXC 引擎下的数据源）。
//
// @Summary LXC 宿主机桥接口
// @Description 返回宿主机 Linux 桥（vmbr0 / lxcbr0 / br0 等）的名称、MAC、MTU、状态、IPv4 地址与接入容器数；仅 LXC 引擎可用
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_bridges [get]
func (h *Handler) LxcBridges(c *gin.Context) {
	rows, err := h.svc.ListLXCBridges()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "查询宿主机桥接口失败："+err.Error())
		return
	}
	response.OK(c, rows)
}
