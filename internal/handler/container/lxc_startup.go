// lxc_startup.go LXC 容器开机自启与启动顺序接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// LxcContainerStartup 查询 LXC 容器开机自启与启动顺序。
//
// @Summary LXC 容器启动策略
// @Description 返回 lxc.start.auto、lxc.start.order 与 lxc.start.delay；order 数字越小越先启动
// @Tags container
// @Produce json
// @Param name query string true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_startup [get]
func (h *Handler) LxcContainerStartup(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	name := strings.TrimSpace(c.Query(`name`))
	if name == `` {
		response.BadRequest(c, `容器名不能为空`)
		return
	}
	info, err := h.svc.LXCContainerStartup(name)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询 LXC 启动策略失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// LxcContainerStartupUpdate 调整 LXC 容器开机自启与启动顺序。
//
// @Summary 调整 LXC 启动策略
// @Description 写入 lxc.start.auto / lxc.start.order / lxc.start.delay；只改配置，不启停容器，下次宿主机启动生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCStartupUpdate true "启动策略参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_startup_update [post]
func (h *Handler) LxcContainerStartupUpdate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCStartupUpdate
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	info, err := h.svc.UpdateLXCContainerStartup(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `调整 LXC 启动策略失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}
