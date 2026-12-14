// lxc_resource.go LXC 容器 CPU / 内存规格查询与调整接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// LxcContainerResource 查询 LXC 容器资源规格。
//
// @Summary LXC 容器资源规格
// @Description 返回 CPU 核数、内存 / swap 上限、当前内存占用与 CPU 使用率；运行中从 cgroup2 读取实时数据
// @Tags container
// @Produce json
// @Param name query string true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_resource [get]
func (h *Handler) LxcContainerResource(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	name := strings.TrimSpace(c.Query(`name`))
	if name == `` {
		response.BadRequest(c, `容器名不能为空`)
		return
	}
	info, err := h.svc.LXCContainerResource(name)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询 LXC 容器规格失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// LxcContainerResourceUpdate 调整 LXC 容器资源规格。
//
// @Summary 调整 LXC 容器资源规格
// @Description 写入 config 中的 cgroup2 键；运行中容器通过 lxc-cgroup 热更新 CPU cpuset、内存与 swap，停机容器重启后生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containerdata.LXCResourceUpdate true "规格参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_resource_update [post]
func (h *Handler) LxcContainerResourceUpdate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containerdata.LXCResourceUpdate
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	info, err := h.svc.UpdateLXCContainerResource(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `调整 LXC 容器规格失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}
