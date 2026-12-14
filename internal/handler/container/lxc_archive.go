// lxc_archive.go LXC 容器模板、克隆与镜像导出接口（后台任务）。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// LxcContainerTemplate 把容器制作为本地模板镜像（后台任务）。
//
// @Summary LXC 制作模板镜像
// @Description 创建「制作 LXC 模板」后台任务并立即返回 task_id；任务会停止容器、打包 rootfs 到 /opt/gopanel/data/lxc/images/local/<template_name>，完成后恢复运行，过程见任务日志
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.TemplateContainerOptions true "模板参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "模板参数非法"
// @Failure 409 {object} response.Response "已有模板制作任务进行中"
// @Router /manager/container/lxc_container_template [post]
func (h *Handler) LxcContainerTemplate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.TemplateContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	taskID, err := h.svc.LXCTemplateCreateTask(opt)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `已有模板制作任务进行中，请等待其完成`)
	default:
		_ = c.Error(err)
		response.BadRequest(c, `制作模板镜像失败：`+err.Error())
	}
}

// LxcContainerClone 克隆 LXC 容器（后台任务）。
//
// @Summary LXC 克隆容器
// @Description 复制 rootfs、面板附加磁盘与配置，分配新的数字 ID；默认不启动新容器；
// @Description rootfs 较大时耗时可能达分钟级，接口立即返回后台任务 ID
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CloneContainerOptions true "克隆参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "容器名不合法 / 已被占用等"
// @Failure 409 {object} response.Response "同一容器已有克隆任务进行中"
// @Router /manager/container/lxc_container_clone [post]
func (h *Handler) LxcContainerClone(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.CloneContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	taskID, err := h.svc.CloneLXCContainerTask(opt)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该容器已有克隆任务进行中，请等待完成`)
	default:
		_ = c.Error(err)
		response.BadRequest(c, `克隆容器失败：`+err.Error())
	}
}

// LxcContainerExport 导出 LXC 容器 rootfs 归档（后台任务）。
//
// @Summary LXC 导出容器镜像
// @Description 停止容器后把 rootfs 打包为 tar.gz 写入任务产物目录，完成后恢复原运行状态；
// @Description 接口立即返回后台任务 ID，任务成功后在任务中心或进度弹窗下载归档
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.ExportContainerOptions true "导出参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "容器名不合法 / 容器不存在"
// @Failure 409 {object} response.Response "同一容器已有导出任务进行中"
// @Router /manager/container/lxc_container_export [post]
func (h *Handler) LxcContainerExport(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.ExportContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	taskID, err := h.svc.ExportLXCContainerTask(opt.Name)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该容器已有导出任务进行中，请等待完成`)
	default:
		_ = c.Error(err)
		response.BadRequest(c, `导出容器镜像失败：`+err.Error())
	}
}
