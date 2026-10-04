// docker_detail.go 容器 / 镜像详情读取 handler（列表页点击名称后展开的详情抽屉）。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
)

// ContainerDetail 容器详情。
//
// @Summary 容器详情
// @Description 返回指定容器的运行态与配置明细（状态、镜像、端口、挂载、网络、环境变量等）
// @Tags docker
// @Produce json
// @Param id query string true "容器ID或名称"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/container_detail [get]
func (h *Handler) ContainerDetail(c *gin.Context) {
	ref := c.Query(`id`)
	if ref == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	detail, err := h.svc.ContainerDetail(ref)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "读取容器详情失败: "+err.Error())
		return
	}
	response.OK(c, detail)
}

// ImageDetail 镜像详情。
//
// @Summary 镜像详情
// @Description 返回指定镜像的配置明细（标签、摘要、大小、架构、环境变量、暴露端口等）
// @Tags docker
// @Produce json
// @Param id query string true "镜像ID或标签"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/image_detail [get]
func (h *Handler) ImageDetail(c *gin.Context) {
	ref := c.Query(`id`)
	if ref == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	detail, err := h.svc.ImageDetail(ref)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "读取镜像详情失败: "+err.Error())
		return
	}
	response.OK(c, detail)
}
