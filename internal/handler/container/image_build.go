// image_build.go 镜像构建与漏洞扫描路由。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ImageBuild 从宿主机目录构建镜像（后台任务，逐行回传构建日志）。
//
// @Summary 构建镜像
// @Description 把宿主机上下文目录打包为 tar 交给目标引擎的 /build 接口；构建输出写入任务日志，成功后镜像落在目标引擎
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.ImageBuildOptions true "构建上下文、Dockerfile、标签与构建参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "上下文不存在、标签为空或引擎不支持构建"
// @Failure 409 {object} response.Response "同一标签已有构建任务进行中"
// @Router /manager/container/image_build [post]
func (h *Handler) ImageBuild(c *gin.Context) {
	var req containerdata.ImageBuildOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误: `+err.Error())
		return
	}
	taskID, err := h.svc.BuildImageTask(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该镜像标签已有构建任务进行中，请等待完成`)
	default:
		response.BadRequest(c, err.Error())
	}
}

// ImageScan 使用 Trivy 扫描镜像漏洞（后台任务）。
//
// @Summary 扫描镜像漏洞
// @Description 调用宿主机 Trivy 扫描本地 Docker 兼容引擎中的镜像，任务结果返回各等级计数与重点漏洞
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.ImageScanOptions true "镜像引用、目标端点与关注等级"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "镜像引用非法、未安装 trivy 或远程引擎不支持"
// @Failure 409 {object} response.Response "同一镜像已有扫描任务进行中"
// @Router /manager/container/image_scan [post]
func (h *Handler) ImageScan(c *gin.Context) {
	var req containerdata.ImageScanOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误: `+err.Error())
		return
	}
	taskID, err := h.svc.ScanImageTask(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该镜像已有扫描任务进行中，请等待完成`)
	default:
		response.BadRequest(c, err.Error())
	}
}
