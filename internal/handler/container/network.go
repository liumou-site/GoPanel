// 网络管理接口：创建 / 删除 / 连接容器 / 断开容器。
//
// 只读查询（列表 / 详情）在 docker_query.go 与 docker_detail.go，
// 未使用网络清理在 docker_infra_clean.go，本文件补齐写操作。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// NetworkCreate 创建网络。
//
// @Summary 创建网络
// @Description 创建自定义网络，支持 IPv4 / IPv6 双栈与指定子网、网关、驱动选项、标签。
// @Description 失败时 message 为可执行的业务提示，并带业务错误码（见下方 400 说明）
// @Tags container
// @Accept json
// @Produce json
// @Param body body containersvc.NetworkCreateInput true "网络配置"
// @Success 200 {object} response.Response "返回 {id, name, warning}"
// @Failure 400 {object} response.Response "参数不合法 / 地址池耗尽(DOCKER.NETWORK.IPV6_POOL_EXHAUSTED) / 子网重叠 / 同名网络已存在"
// @Failure 503 {object} response.Response "Docker 引擎不可用"
// @Router /manager/container/network_create [post]
func (h *Handler) NetworkCreate(c *gin.Context) {
	if !requireNetworkWrite(c) {
		return
	}
	var req containersvc.NetworkCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.CreateNetworkAt(c.Query(`endpoint`), &req)
	if err != nil {
		infraError(c, err, "创建网络")
		return
	}
	response.Success(c, "操作成功", res)
}

// NetworkRemove 删除网络。
//
// @Summary 删除网络
// @Description 按 ID 或名称删除网络（被容器占用时由引擎拒绝，返回 DOCKER.NETWORK.IN_USE）
// @Tags container
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "删除失败"
// @Router /manager/container/network_remove [post]
func (h *Handler) NetworkRemove(c *gin.Context) {
	if !requireNetworkWrite(c) {
		return
	}
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	if err := h.svc.RemoveNetworkAt(c.Query("endpoint"), id); err != nil {
		infraError(c, err, "删除网络")
		return
	}
	response.Success(c, "操作成功", nil)
}

// NetworkConnect 连接容器到网络。
//
// @Summary 连接容器到网络
// @Description 把容器接入指定网络，可指定静态 IPv4 / IPv6 地址与网络别名
// @Tags container
// @Accept json
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param body body containersvc.NetworkConnectInput true "容器与端点配置"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法 / 连接失败"
// @Router /manager/container/network_connect [post]
func (h *Handler) NetworkConnect(c *gin.Context) {
	if !requireNetworkWrite(c) {
		return
	}
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	var req containersvc.NetworkConnectInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.ConnectNetworkAt(c.Query(`endpoint`), id, &req); err != nil {
		infraError(c, err, "连接容器到网络")
		return
	}
	response.Success(c, "操作成功", nil)
}

// NetworkDisconnect 断开容器与网络。
//
// @Summary 断开容器与网络
// @Description 把容器从指定网络断开，force=true 时强制断开（运行中容器也可断）
// @Tags container
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param container query string true "容器ID或名称"
// @Param force query bool false "是否强制断开（默认 false）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法 / 断开失败"
// @Router /manager/container/network_disconnect [post]
func (h *Handler) NetworkDisconnect(c *gin.Context) {
	if !requireNetworkWrite(c) {
		return
	}
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	container := c.Query("container")
	if strings.Compare(container, ``) == 0 {
		response.BadRequest(c, "container 参数不能为空")
		return
	}
	force := strings.EqualFold(c.Query("force"), `true`)
	if err := h.svc.DisconnectNetworkAt(c.Query(`endpoint`), id, container, force); err != nil {
		infraError(c, err, "断开容器与网络")
		return
	}
	response.Success(c, "操作成功", nil)
}

// NetworkUpdate 更新网络配置。
//
// @Summary 更新网络配置
// @Description 更新网络的 IPv4 / IPv6 开关、子网、网关、驱动选项与内部标记（Docker 语义为重建网络，需先断开网络内所有容器；改子网须 force=true 显式确认）。
// @Description 重建失败但网络已删除时返回 DOCKER.NETWORK.RECREATE_FAILED，提示可执行的恢复动作
// @Tags container
// @Accept json
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param body body containersvc.NetworkUpdateInput true "要修改的字段（未传的字段保持原值）"
// @Success 200 {object} response.Response "返回 {id, name, ipv4, ipv6, changed, recreated, warning}"
// @Failure 400 {object} response.Response "参数不合法 / 网络被占用(DOCKER.NETWORK.IN_USE) / 重建失败(DOCKER.NETWORK.RECREATE_FAILED)"
// @Failure 404 {object} response.Response "网络不存在(DOCKER.NETWORK.NOT_FOUND)"
// @Failure 503 {object} response.Response "Docker 引擎不可用"
// @Router /manager/container/network_update [post]
func (h *Handler) NetworkUpdate(c *gin.Context) {
	if !requireNetworkWrite(c) {
		return
	}
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	var req containersvc.NetworkUpdateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.UpdateNetworkAt(c.Query(`endpoint`), id, &req)
	if err != nil {
		infraError(c, err, "更新网络")
		return
	}
	response.Success(c, "操作成功", res)
}
