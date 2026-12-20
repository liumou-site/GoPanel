// 镜像清理接口。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ImageClean 清理候选查询与后台清理。
//
// @Summary 镜像清理候选
// @Description 按模式返回可清理镜像（untagged 未标签 / unused 未使用）
// @Tags container
// @Produce json
// @Param mode query string true "untagged 或 unused"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/image_clean [get]
func (h *Handler) ImageClean(c *gin.Context) {
	mode := c.Query("mode")
	if strings.Compare(mode, containersvc.ImageCleanUntagged) != 0 && strings.Compare(mode, containersvc.ImageCleanUnused) != 0 {
		response.BadRequest(c, "mode 参数不合法")
		return
	}
	rows, err := h.svc.ListCleanImages(mode)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询可清理镜像失败")
		return
	}
	response.Success(c, "操作成功", rows)
}

// CleanRequest 批量清理请求体。
type CleanRequest struct {
	IDs  []string `json:"ids"`  // 待删除镜像 ID 列表（可空，空则按 mode 全量）
	Mode string   `json:"mode"` // 清理模式：untagged / unused
}

// ImageCleanSubmit 创建镜像清理后台任务。
//
// @Summary 批量清理镜像
// @Description 创建后台清理任务并立即返回 task_id：逐条删除镜像、汇总释放空间，进度经任务中心轮询；前端不设请求超时
// @Tags container
// @Accept json
// @Produce json
// @Param body body CleanRequest true "待删除镜像 ID 列表与清理模式"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "同类清理任务进行中"
// @Router /manager/container/image_clean [post]
func (h *Handler) ImageCleanSubmit(c *gin.Context) {
	var p CleanRequest
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请求参数不合法")
		return
	}
	if len(p.IDs) == 0 && strings.Compare(p.Mode, ``) == 0 {
		response.BadRequest(c, "请选择要清理的镜像")
		return
	}
	id, err := h.svc.CleanImagesTask(containersvc.ImageCleanRequest{IDs: p.IDs, Mode: p.Mode})
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: id})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有清理任务正在进行中，请稍后再试")
	default:
		response.BadRequest(c, "创建清理任务失败: "+err.Error())
	}
}

// BuildCachePrune 清理未使用的 Docker 构建缓存（后台任务）。
//
// @Summary 清理构建缓存
// @Description 删除未被构建引用的 Docker 构建缓存（不删除镜像层、容器或卷）；
// @Description 缓存较大时耗时可达分钟级，接口立即返回后台任务 ID，
// @Description 结果（清理条数与释放空间）见任务中心或进度弹窗
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "已有清理任务进行中"
// @Router /manager/container/build_cache_prune [post]
func (h *Handler) BuildCachePrune(c *gin.Context) {
	taskID, err := h.svc.PruneBuildCacheTask()
	if errors.Is(err, tasksvc.ErrTaskRunning) {
		response.Conflict(c, "已有构建缓存清理任务进行中，请等待完成")
		return
	}
	if err != nil {
		_ = c.Error(err)
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}
