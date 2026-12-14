// compose_recreate.go 编排快捷重建接口（自 docker_compose_handlers.go 拆出）。
package container

import (
	"errors"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ComposeRecreateRequest 快捷重建编排请求（不修改编排 YAML）。
type ComposeRecreateRequest struct {
	Name     string `json:"name"`     // 编排项目名（唯一标识）
	Endpoint string `json:"endpoint"` // 项目所属引擎端点（多引擎聚合时必传）
	Pull     bool   `json:"pull"`     // true=先逐镜像拉取最新镜像再重建；false=仅强制重建容器
}

// ComposeRecreate 快捷重建编排（不改编排 YAML）：创建后台任务立即返回 task_id。
// pull=true 时先逐镜像拉取最新镜像再强制重建容器，pull=false 时仅强制重建。
// 同一编排项目已有运行中的更新任务时返回 409（与创建编排同口径）。
//
// @Summary 快捷重建编排
// @Description 不修改编排 YAML，创建后台任务按选项拉取镜像并 docker compose up -d --force-recreate，返回 task_id 供弹窗与任务中心轮询进度
// @Tags container
// @Accept json
// @Produce json
// @Param body body ComposeRecreateRequest true "项目名与是否拉取最新镜像"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 400 {object} response.Response "参数错误 / 未找到编排配置文件"
// @Failure 409 {object} response.Response "同名编排任务进行中"
// @Router /manager/container/compose_recreate [post]
func (h *Handler) ComposeRecreate(c *gin.Context) {
	var req ComposeRecreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.Compare(strings.TrimSpace(req.Name), ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	taskID, err := h.svc.RecreateComposeTaskAt(req.Name, req.Pull, req.Endpoint)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "该编排已有进行中的任务，请稍后再试")
	default:
		response.BadRequest(c, "创建编排重建任务失败: "+err.Error())
	}
}
