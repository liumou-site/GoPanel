package container

// lxc_container_create.go LXC 容器创建相关接口：创建前预检与创建。
//
// 从 lxc_image.go 拆出：镜像管理已经很长，创建流程（预检 → 创建 → 启动
// 确认）是独立的一条链路，单独成文件更清楚。

import (
	"strings"

	"cnb.cool/liuyi178/library/response"
	lxcapi "cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"github.com/gin-gonic/gin"
)

// LxcContainerPreflight 创建前预检：参数、镜像、桥接口、内存/磁盘、静态 IP 冲突。
//
// @Summary 预检 LXC 创建参数
// @Description 返回逐项检查结果与最终创建计划（补全默认桥、默认资源），不产生任何写操作
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CreateContainerOptions true "创建参数"
// @Success 200 {object} response.Response "预检结果"
// @Router /manager/container/lxc_container_preflight [post]
func (h *Handler) LxcContainerPreflight(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var req lxcapi.CreateContainerOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	response.Success(c, "操作成功", lxcapi.PreflightContainer(req))
}

// LxcContainerCreate 从缓存镜像或本地镜像创建 LXC 容器。
//
// @Summary 创建 LXC 容器
// @Description remote 镜像使用 download 模板（优先命中缓存）；local 镜像解包 rootfs；创建后确认 RUNNING
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CreateContainerOptions true "创建参数"
// @Success 200 {object} response.Response "创建结果（含步骤与启动日志）"
// @Router /manager/container/lxc_container_create [post]
func (h *Handler) LxcContainerCreate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var req lxcapi.CreateContainerOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	if strings.Compare(strings.TrimSpace(req.Mirror), ``) == 0 {
		req.Mirror = containersettings.LXCMirrorGet().Mirror
	}
	result, err := lxcapi.CreateContainer(c.Request.Context(), req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}
