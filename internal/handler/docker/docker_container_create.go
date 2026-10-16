// docker_container_create.go 创建容器接口（对齐 1Panel 的创建容器表单）。
package docker

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
)

// ContainerCreate 创建容器：校验通过后创建后台任务（镜像检查/拉取 → 创建 →
// 启动），返回 task_id 供弹窗与任务中心轮询；同名容器已存在时拒绝。
//
// @Summary 创建容器
// @Description 校验入参后创建后台任务（镜像检查或拉取 → 创建容器 → 启动），返回 task_id
// @Tags docker
// @Accept json
// @Produce json
// @Param body body dockersvc.ContainerCreateInput true "容器配置"
// @Success 200 {object} response.Body "返回 {name, task_id}"
// @Failure 400 {object} response.Body "参数不合法 / 容器已存在"
// @Failure 409 {object} response.Body "同名容器任务进行中"
// @Router /manager/docker/container_create [post]
func (h *Handler) ContainerCreate(c *gin.Context) {
	var req dockersvc.ContainerCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	taskID, err := h.svc.CreateContainer(&req)
	switch {
	case err == nil:
		response.OK(c, gin.H{"name": req.Name, "task_id": taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "同名容器创建任务正在进行中，请稍后再试")
	case codedError(c, err):
		// 已带业务错误码（容器重名 / 网络前置校验 / 固定 IP 不合法等）：
		// 文案由 service 层给出，这里只补日志详情。
	default:
		response.BadRequest(c, "创建容器失败: "+err.Error())
	}
}
