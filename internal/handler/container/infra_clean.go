// 网络 / 卷 / 停止容器清理接口。
package container

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// InfraClean 清理候选查询（容器 / 网络 / 卷）。
//
// @Summary 清理候选查询
// @Description 返回清理候选：kind=container 为停止的容器（exited/created/dead），network 为未使用网络，volume 为未使用卷
// @Tags container
// @Produce json
// @Param kind query string true "container / network / volume"
// @Param engine query string false "引擎类型筛选（网络 / 卷聚合时生效）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/infra_clean [get]
func (h *Handler) InfraClean(c *gin.Context) {
	kind := c.Query("kind")
	if !isCleanKind(kind) {
		response.BadRequest(c, "kind 参数不合法")
		return
	}
	if strings.Compare(kind, containersvc.CleanKindNetwork) == 0 || strings.Compare(kind, containersvc.CleanKindVolume) == 0 {
		rows, degraded, err := h.svc.ListCleanInfraAggregated(kind, c.Query("engine"))
		if err != nil {
			_ = c.Error(err)
			httperr.Failure(c, "查询可清理资源失败", err)
			return
		}
		response.Success(c, "操作成功", containersvc.CleanInfraListResult{Items: rows, Degraded: degraded})
		return
	}
	rows, err := h.svc.ListCleanInfra(kind)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询可清理资源失败", err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// InfraCleanRequest 批量清理请求体。
type InfraCleanRequest struct {
	Kind string   `json:"kind"` // container / network / volume
	IDs  []string `json:"ids"`  // 待删除标识：容器/网络为 ID，卷为名称
}

// InfraCleanSubmit 创建容器 / 网络 / 卷清理后台任务。
//
// @Summary 批量清理资源
// @Description 创建后台清理任务并立即返回 task_id：逐条删除停止的容器 / 未使用网络或卷（容器不带 force，运行中会被引擎拒绝），
// @Description 结束时汇总删除数与释放空间；进度经任务中心轮询，前端不设请求超时
// @Tags container
// @Accept json
// @Produce json
// @Param body body InfraCleanRequest true "清理类型与标识列表"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "同类清理任务进行中"
// @Router /manager/container/infra_clean [post]
func (h *Handler) InfraCleanSubmit(c *gin.Context) {
	var p InfraCleanRequest
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请求参数不合法")
		return
	}
	if !isCleanKind(p.Kind) {
		response.BadRequest(c, "kind 参数不合法")
		return
	}
	if len(p.IDs) == 0 {
		response.BadRequest(c, "请选择要清理的资源")
		return
	}
	id, err := h.svc.InfraCleanTask(p.Kind, p.IDs)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: id})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有清理任务正在进行中，请稍后再试")
	default:
		response.BadRequest(c, "创建清理任务失败: "+err.Error())
	}
}

// isCleanKind 校验清理对象类型。
func isCleanKind(kind string) bool {
	switch kind {
	case containersvc.CleanKindContainer, containersvc.CleanKindImage,
		containersvc.CleanKindNetwork, containersvc.CleanKindVolume:
		return true
	}
	return false
}
