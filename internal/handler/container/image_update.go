// image_update.go 镜像更新检测与拉取更新路由。
package container

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// ImageUpdateCheck 镜像更新检测（对比本地与远端 manifest 摘要）。
//
// @Summary 镜像更新检测
// @Description 查询远端仓库当前摘要并与本地对比；id 缺省时检测全部带标签镜像。单个镜像失败不阻断整体，失败原因写入该条目 reason
// @Tags container
// @Produce json
// @Param id query string false "镜像 ID（缺省时检测全部带标签镜像）"
// @Param endpoint query string false "目标引擎端点；聚合列表按引擎分组传入"
// @Success 200 {object} response.Response "操作成功（data 为检测结果数组）"
// @Router /manager/container/image_update_check [get]
func (h *Handler) ImageUpdateCheck(c *gin.Context) {
	var ids []string
	if id := c.Query("id"); strings.Compare(id, ``) != 0 {
		ids = []string{id}
	}
	rows, err := h.svc.CheckImagesUpdateAt(c.Query("endpoint"), ids)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "镜像更新检测失败", err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// ImageUpdate 拉取镜像更新（创建后台任务，逐层进度经任务中心轮询）。
//
// @Summary 拉取镜像更新
// @Description 创建「拉取镜像最新版本」后台任务并立即返回 task_id；完成后对比前后镜像 ID 并统计待重建容器。无标签镜像无法拉取
// @Tags container
// @Produce json
// @Param id query string true "镜像 ID"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Router /manager/container/image_update [post]
func (h *Handler) ImageUpdate(c *gin.Context) {
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	taskID, err := h.svc.PullImageUpdateTaskAt(c.Query("endpoint"), id)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}
