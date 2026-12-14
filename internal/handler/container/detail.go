// detail.go 容器 / 镜像详情读取 handler（列表页点击名称后展开的详情抽屉）。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// ContainerDetail 容器详情。
//
// @Summary 容器详情
// @Description 返回指定容器的运行态与配置明细（状态、镜像、端口、挂载、网络、环境变量等）
// @Tags container
// @Produce json
// @Param id query string true "容器ID或名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_detail [get]
func (h *Handler) ContainerDetail(c *gin.Context) {
	ref := c.Query(`id`)
	if strings.Compare(ref, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	detail, err := h.svc.ContainerDetail(ref)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取容器详情失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", detail)
}

// ImageDetail 镜像详情。
//
// @Summary 镜像详情
// @Description 返回指定镜像的配置明细（标签、摘要、大小、架构、环境变量、暴露端口等）
// @Tags container
// @Produce json
// @Param id query string true "镜像ID或标签"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/image_detail [get]
func (h *Handler) ImageDetail(c *gin.Context) {
	ref := c.Query(`id`)
	if strings.Compare(ref, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	detail, err := h.svc.ImageDetailAt(c.Query(`endpoint`), ref)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取镜像详情失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", detail)
}

// NetworkDetail 网络详情。
//
// @Summary 网络详情
// @Description 返回指定网络的配置与运行态明细（驱动、作用域、IPAM 子网、驱动选项、标签、已连接容器与子网分配状态）
// @Tags container
// @Produce json
// @Param id query string true "网络ID或名称"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/network_detail [get]
func (h *Handler) NetworkDetail(c *gin.Context) {
	ref := c.Query(`id`)
	if strings.Compare(ref, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	detail, err := h.svc.NetworkDetailAt(c.Query(`endpoint`), ref)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取网络详情失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", detail)
}

// VolumeDetail 卷详情。
//
// @Summary 卷详情
// @Description 返回指定命名卷的明细（驱动、作用域、宿主机挂载点、创建时间、驱动选项、标签与底层状态，并附引用容器数、占用空间与正在使用该卷的容器）
// @Tags container
// @Produce json
// @Param name query string true "卷名"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/volume_detail [get]
func (h *Handler) VolumeDetail(c *gin.Context) {
	ref := c.Query(`name`)
	if strings.Compare(ref, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	detail, err := h.svc.VolumeDetailAt(c.Query(`endpoint`), ref)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取卷详情失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", detail)
}
