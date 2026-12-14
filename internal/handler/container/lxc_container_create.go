package container

// lxc_container_create.go LXC 容器创建相关接口：创建前预检与创建。
//
// 从 lxc_image.go 拆出：镜像管理已经很长，创建流程（预检 → 创建 → 启动
// 确认）是独立的一条链路，单独成文件更清楚。

import (
	"errors"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	lxcapi "cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// LxcContainerPreflight 创建前预检：参数、镜像、桥接口、内存/磁盘、静态 IP 冲突。
//
// @Summary 预检 LXC 创建参数
// @Description 返回逐项检查结果与最终创建计划（补全默认桥、默认资源与默认系统磁盘 10 GiB），不产生任何写操作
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

// LxcContainerCreate 从缓存镜像或本地镜像创建 LXC 容器（后台任务）。
//
// @Summary 创建 LXC 容器（后台任务）
// @Description remote 镜像使用 download 模板（优先命中缓存）；local 镜像解包 rootfs；
// @Description 系统磁盘以 ext4 loop 镜像承载（rootfs_size_gb，默认 10 GiB），具备硬性容量限制；
// @Description 接口立即返回后台任务 ID，预检 / 网络 / rootfs / 配置 / DNS / 启动各步骤实时写入任务日志
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CreateContainerOptions true "创建参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "参数或镜像不可用"
// @Failure 409 {object} response.Response "已有 LXC 创建任务进行中"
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
	taskID, err := h.svc.LXCCreateTask(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `已有 LXC 创建任务进行中，请等待其完成`)
	default:
		_ = c.Error(err)
		response.BadRequest(c, `创建 LXC 容器失败：`+err.Error())
	}
}
