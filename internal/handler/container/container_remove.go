// 容器批量删除接口（后台任务化）。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ContainerRemoveRequest 容器批量删除请求体。
type ContainerRemoveRequest struct {
	IDs []string `json:"ids"` // 待删除容器 ID 列表（与列表页单条删除同口径，force=1）
}

// ContainerRemoveSubmit 创建容器批量删除后台任务。
//
// @Summary 批量删除容器
// @Description 创建后台删除任务并立即返回 task_id：逐条 force 删除选中容器（运行中的由引擎先结束进程），
// @Description 单条失败不中断后续条目，结束时汇总成功 / 失败数；进度经任务中心轮询，前端不设请求超时
// @Tags container
// @Accept json
// @Produce json
// @Param body body ContainerRemoveRequest true "待删除容器 ID 列表"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "已有批量删除任务进行中"
// @Router /manager/container/containers_remove [post]
func (h *Handler) ContainerRemoveSubmit(c *gin.Context) {
	var p ContainerRemoveRequest
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请求参数不合法")
		return
	}
	if len(p.IDs) == 0 {
		response.BadRequest(c, "请选择要删除的容器")
		return
	}
	id, err := h.svc.ContainerRemoveTask(p.IDs)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: id})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有批量删除任务正在进行中，请稍后再试")
	default:
		response.BadRequest(c, "创建删除任务失败: "+err.Error())
	}
}
