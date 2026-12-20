// image_export.go 镜像导出为 tar 归档（后台任务）。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ImageExport 创建镜像导出后台任务。
//
// @Summary 导出镜像（后台任务）
// @Description 将指定镜像通过 Docker ImageSave 打包为 tar，后台写入配置目录并立即返回 task_id；文件默认保留 24 小时，可在任务中心下载
// @Tags container
// @Produce json
// @Param image query string true "镜像引用（优先标签，无标签时用镜像 ID）"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "同一镜像已有导出任务进行中"
// @Router /manager/container/image_export [post]
func (h *Handler) ImageExport(c *gin.Context) {
	image := c.Query(`image`)
	if strings.Compare(image, ``) == 0 {
		response.BadRequest(c, "image 参数不能为空")
		return
	}
	taskID, err := h.svc.ExportImageTask(image, c.Query(`endpoint`))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "该镜像已有导出任务进行中，请等待其完成")
	default:
		httperr.Internal(c, err)
	}
}
