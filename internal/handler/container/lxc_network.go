// lxc_network.go LXC 引擎的网络视图接口：宿主机桥接口与网络修复。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// LxcNetworkInterfaces LXC 创建容器可选的宿主网卡（Linux 桥与物理网卡）。
//
// @Summary LXC 宿主网卡列表
// @Description 返回可用于创建 LXC 容器的 Linux 桥与物理网卡；桥接口对应 veth，物理网卡对应 macvlan。仅 LXC 引擎可用
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_network_interfaces [get]
func (h *Handler) LxcNetworkInterfaces(c *gin.Context) {
	rows, err := h.svc.ListLXCNetworkInterfaces()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "查询宿主机网卡失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// LxcBridges LXC 宿主机桥接口列表（网络页在 LXC 引擎下的数据源）。
//
// @Summary LXC 宿主机桥接口
// @Description 返回宿主机 Linux 桥（vmbr0 / lxcbr0 / br0 等）的名称、MAC、MTU、状态、IPv4 地址与接入容器数；仅 LXC 引擎可用
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bridges [get]
func (h *Handler) LxcBridges(c *gin.Context) {
	rows, err := h.svc.ListLXCBridges()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "查询宿主机桥接口失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// LxcNetworkInspect 检查 LXC 网络是否具备容器联网条件。
//
// @Summary LXC 网络自检
// @Description 检查桥接口、IPv4、DHCP、IPv4 转发、FORWARD 放行与 MASQUERADE 规则；仅 LXC 引擎可用
// @Tags container
// @Produce json
// @Param bridge query string false "桥接口名，默认 lxcbr0"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_network [get]
func (h *Handler) LxcNetworkInspect(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	status, err := h.svc.InspectLXCNetwork(lxcapi.NetworkCreateOptions{
		Bridge: strings.TrimSpace(c.Query(`bridge`)),
	})
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "检查 LXC 网络失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", status)
}

// LxcNetworkEnsure 创建或修复 LXC 网络（幂等）。
//
// @Summary 创建或修复 LXC 网络
// @Description 创建桥、配置地址与 DHCP，并补齐 FORWARD 放行和 MASQUERADE 规则；已在云平台验证可解决容器无法联网问题
// @Tags container
// @Accept json
// @Produce json
// @Param options body lxcapi.NetworkCreateOptions true "网络参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_network [post]
func (h *Handler) LxcNetworkEnsure(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.NetworkCreateOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, "请求参数错误："+err.Error())
		return
	}
	status, err := h.svc.EnsureLXCNetwork(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "创建或修复 LXC 网络失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", status)
}
