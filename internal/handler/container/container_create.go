// container_create.go 创建容器接口（对齐 1Panel 的创建容器表单）。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ContainerCreate 创建容器：校验通过后创建后台任务（镜像检查/拉取 → 创建 →
// 启动），返回 task_id 供弹窗与任务中心轮询；同名容器已存在时拒绝。
//
// @Summary 创建容器
// @Description 校验入参后创建后台任务（镜像检查或拉取 → 创建容器 → 启动），返回 task_id
// @Tags container
// @Accept json
// @Produce json
// @Param body body containersvc.ContainerCreateInput true "容器配置"
// @Success 200 {object} response.Response "返回 {name, task_id}"
// @Failure 400 {object} response.Response "参数不合法 / 容器已存在"
// @Failure 409 {object} response.Response "同名容器任务进行中"
// @Router /manager/container/container_create [post]
func (h *Handler) ContainerCreate(c *gin.Context) {
	var req containersvc.ContainerCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	taskID, err := h.svc.CreateContainer(&req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskNameStartResponse{Name: req.Name, TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "同名容器创建任务正在进行中，请稍后再试")
	case codedError(c, err):
		// 已带业务错误码（容器重名 / 网络前置校验 / 固定 IP 不合法等）：
		// 文案由 service 层给出，这里只补日志详情。
	default:
		response.BadRequest(c, "创建容器失败: "+err.Error())
	}
}
