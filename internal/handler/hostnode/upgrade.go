// upgrade.go 节点 agent 升级相关的 HTTP 接口（状态查询与指令下发）。
//
// 批量端点的路径刻意用静态段 `upgrade`（/hostnode/upgrade、/hostnode/upgrade/check）
// 而不是 /hostnode/batch/*：前者一眼看出是「升级」这件资源级操作，
// 且 gin 支持同层静态段与参数段共存（`upgrade` 优先于 `:id` 匹配）。
package hostnode

import (
	"errors"
	"io"
	"net/http"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// UpgradeStatus 查询节点升级状态（当前版本 / 最新版本 / 是否可升级）。
//
// @Summary 节点升级状态
// @Description 向节点查询升级状态并刷新缓存：当前版本、最新可用版本、是否可升级、更新方式与升级进度
// @Tags hostnode
// @Produce json
// @Param id path string true "节点UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 502 {object} response.Response "节点不可达"
// @Router /hostnode/{id}/upgrade [get]
func (h *Handler) UpgradeStatus(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.CheckUpgrade(uuid)
	if err != nil {
		h.upgradeError(c, err, "查询节点升级状态失败")
		return
	}
	response.Success(c, "操作成功", view)
}

// Upgrade 向节点下发升级指令（后台下载，restart=true 时自动重启生效）。
//
// @Summary 升级节点 Agent
// @Description 下发升级指令：节点在后台检查并下载升级包；restart=true 时下载完成后自动重启生效
// @Tags hostnode
// @Accept json
// @Produce json
// @Param id path string true "节点UUID"
// @Param body body hostnodedata.UpgradeInput false "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 502 {object} response.Response "节点不可达"
// @Router /hostnode/{id}/upgrade [post]
func (h *Handler) Upgrade(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	in := hostnodedata.UpgradeInput{}
	// body 可选：不带 body 时按「只下载不重启」处理
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.StartUpgrade(uuid, in.Restart)
	if err != nil {
		h.upgradeError(c, err, "下发升级指令失败")
		return
	}
	response.Success(c, "操作成功", view)
}

// UpgradeCheckAll 批量检查全部在线节点的升级状态（后台任务）。
//
// @Summary 批量检查节点升级状态
// @Description 并发检查所有在线节点的升级状态并刷新缓存（不影响离线节点）；
// @Description 节点较多或部分节点网络差时耗时可达分钟级，接口立即返回后台任务 ID，
// @Description 逐节点结果见任务日志
// @Tags hostnode
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "已有批量检查任务进行中"
// @Router /hostnode/upgrade/check [post]
func (h *Handler) UpgradeCheckAll(c *gin.Context) {
	taskID, err := h.svc.CheckUpgradeAllTask()
	if errors.Is(err, tasksvc.ErrTaskRunning) {
		response.Conflict(c, "已有批量检查任务进行中，请等待完成")
		return
	}
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "创建批量检查任务失败", err)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}

// UpgradeBatch 批量升级节点 Agent（后台任务）。
//
// @Summary 批量升级节点 Agent
// @Description uuids 为空时自动挑选「在线且可升级」的节点；显式指定时按 uuid 下发，
// @Description 不存在或离线的节点如实报失败；接口立即返回后台任务 ID，逐节点结果见任务日志
// @Tags hostnode
// @Accept json
// @Produce json
// @Param body body hostnodedata.UpgradeInput true "请求体"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "没有符合条件的节点"
// @Failure 409 {object} response.Response "已有批量升级任务进行中"
// @Router /hostnode/upgrade [post]
func (h *Handler) UpgradeBatch(c *gin.Context) {
	in := hostnodedata.UpgradeInput{}
	if err := c.ShouldBindJSON(&in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	taskID, err := h.svc.StartUpgradeBatchTask(&in)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有批量升级任务进行中，请等待完成")
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "没有符合条件的节点：请先「检查更新」，或勾选在线且可升级的节点")
	default:
		_ = c.Error(err)
		httperr.Failure(c, "创建批量升级任务失败", err)
	}
}

// upgradeError 升级类接口的统一错误映射：节点不存在 404，其余按网关错误返回原文。
func (h *Handler) upgradeError(c *gin.Context, err error, message string) {
	if errors.Is(err, berrors.ErrNotFound) {
		response.NotFound(c, "节点不存在")
		return
	}
	_ = c.Error(err)
	response.ErrorResponse(c, http.StatusBadGateway, message+"："+err.Error())
}
