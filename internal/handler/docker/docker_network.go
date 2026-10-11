// 网络管理接口：创建 / 删除 / 连接容器 / 断开容器。
//
// 只读查询（列表 / 详情）在 docker_query.go 与 docker_detail.go，
// 未使用网络清理在 docker_infra_clean.go，本文件补齐写操作。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou.site/GoPanel/internal/service/docker"
)

// NetworkCreate 创建网络。
//
// @Summary 创建网络
// @Description 创建自定义网络，支持 IPv4 / IPv6 双栈与指定子网、网关、驱动选项、标签
// @Tags docker
// @Accept json
// @Produce json
// @Param body body dockersvc.NetworkCreateInput true "网络配置"
// @Success 200 {object} response.Body "返回 {id, name, warning}"
// @Failure 400 {object} response.Body "参数不合法"
// @Router /manager/docker/network_create [post]
func (h *Handler) NetworkCreate(c *gin.Context) {
	var req dockersvc.NetworkCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.CreateNetwork(&req)
	if err != nil {
		response.BadRequest(c, "创建网络失败: "+err.Error())
		return
	}
	response.OK(c, res)
}

// NetworkRemove 删除网络。
//
// @Summary 删除网络
// @Description 按 ID 或名称删除网络（被容器占用时由引擎拒绝）
// @Tags docker
// @Produce json
// @Param id query string true "网络ID或名称"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "删除失败"
// @Router /manager/docker/network_remove [post]
func (h *Handler) NetworkRemove(c *gin.Context) {
	id := c.Query("id")
	if id == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	if err := h.svc.RemoveNetwork(id); err != nil {
		response.BadRequest(c, "删除网络失败: "+err.Error())
		return
	}
	response.OK(c, nil)
}

// NetworkConnect 连接容器到网络。
//
// @Summary 连接容器到网络
// @Description 把容器接入指定网络，可指定静态 IPv4 / IPv6 地址与网络别名
// @Tags docker
// @Accept json
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param body body dockersvc.NetworkConnectInput true "容器与端点配置"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数不合法 / 连接失败"
// @Router /manager/docker/network_connect [post]
func (h *Handler) NetworkConnect(c *gin.Context) {
	id := c.Query("id")
	if id == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	var req dockersvc.NetworkConnectInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.ConnectNetwork(id, &req); err != nil {
		response.BadRequest(c, "连接网络失败: "+err.Error())
		return
	}
	response.OK(c, nil)
}

// NetworkDisconnect 断开容器与网络。
//
// @Summary 断开容器与网络
// @Description 把容器从指定网络断开，force=true 时强制断开（运行中容器也可断）
// @Tags docker
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param container query string true "容器ID或名称"
// @Param force query bool false "是否强制断开（默认 false）"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数不合法 / 断开失败"
// @Router /manager/docker/network_disconnect [post]
func (h *Handler) NetworkDisconnect(c *gin.Context) {
	id := c.Query("id")
	if id == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	container := c.Query("container")
	if container == `` {
		response.BadRequest(c, "container 参数不能为空")
		return
	}
	force := c.Query("force") == `true`
	if err := h.svc.DisconnectNetwork(id, container, force); err != nil {
		response.BadRequest(c, "断开网络失败: "+err.Error())
		return
	}
	response.OK(c, nil)
}

// NetworkUpdate 更新网络配置。
//
// @Summary 更新网络配置
// @Description 更新网络的 IPv4 / IPv6 开关、子网、网关、驱动选项与内部标记（Docker 语义为重建网络，需先断开网络内所有容器；改子网须 force=true 显式确认）
// @Tags docker
// @Accept json
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param body body dockersvc.NetworkUpdateInput true "要修改的字段（未传的字段保持原值）"
// @Success 200 {object} response.Body "返回 {id, name, ipv4, ipv6, changed, recreated, warning}"
// @Failure 400 {object} response.Body "参数不合法 / 网络被占用"
// @Router /manager/docker/network_update [post]
func (h *Handler) NetworkUpdate(c *gin.Context) {
	id := c.Query("id")
	if id == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	var req dockersvc.NetworkUpdateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.UpdateNetwork(id, &req)
	if err != nil {
		response.BadRequest(c, "更新网络失败: "+err.Error())
		return
	}
	response.OK(c, res)
}
