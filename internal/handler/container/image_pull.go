// image_pull.go 手动拉取镜像路由（镜像管理页「拉取」按钮）。
package container

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ImagePull 按引用拉取镜像（创建后台任务，逐层进度经任务中心轮询）。
//
// 与 image_update 的区别：更新按本地已有镜像重拉，这里从零拉取用户填写的
// 引用；拉取走镜像站（系统设置 → 镜像站）加速，落地后自动改回正式引用。
//
// @Summary 拉取镜像
// @Description 按镜像引用创建「拉取镜像」后台任务并立即返回 task_id；配置了镜像站时经其加速，拉完改回正式引用并清理临时标签
// @Tags container
// @Produce json
// @Param image query string true "镜像引用（如 nginx:1.27、bitnami/redis:7）"
// @Param mirror query string false "本次拉取的镜像源：空=跟随系统设置，none=直连，否则为镜像加速地址（https://host[:port]）"
// @Param endpoint query string false "目标引擎端点；留空为默认引擎"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "镜像引用为空或不合法"
// @Failure 409 {object} response.Response "同一镜像已有拉取任务进行中"
// @Router /manager/container/image_pull [post]
func (h *Handler) ImagePull(c *gin.Context) {
	image := c.Query(`image`)
	mirror := c.Query(`mirror`)
	endpoint := c.Query(`endpoint`)
	taskID, err := h.svc.PullImageTaskAt(endpoint, image, mirror)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "该镜像已有拉取任务进行中，请等待其完成")
	default:
		response.BadRequest(c, err.Error())
	}
}
