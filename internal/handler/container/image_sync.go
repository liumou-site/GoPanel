// image_sync.go 镜像跨引擎同步接口（创建后台任务）。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ImageSync 把源引擎上的镜像导出并加载到目标引擎（后台任务）。
//
// @Summary 同步镜像到其它引擎
// @Description 创建镜像同步后台任务并立即返回 task_id；源引擎 ImageSave 经流式管道直接交给目标引擎 ImageLoad，不落盘、不经镜像仓库
// @Tags container
// @Accept json
// @Produce json
// @Param body body containersvc.SyncImagesOptions true "镜像列表与源 / 目标引擎端点"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "参数不合法 / 源与目标相同 / 非 Docker 兼容引擎"
// @Failure 409 {object} response.Response "同一批镜像已有同步任务进行中"
// @Router /manager/container/image_sync [post]
func (h *Handler) ImageSync(c *gin.Context) {
	var req containersvc.SyncImagesOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误: `+err.Error())
		return
	}
	taskID, err := h.svc.SyncImagesTask(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该批镜像已有同步任务进行中，请等待完成`)
	default:
		response.BadRequest(c, err.Error())
	}
}
