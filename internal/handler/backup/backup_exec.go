// backup_exec.go 目标枚举、概览统计与备份 / 恢复任务发起。
package backup

import (
	"strconv"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// Targets 可备份目标枚举。
//
// @Summary 可备份目标
// @Description 按 target 返回应用 / 数据库 / 目录白名单目标列表
// @Tags backup
// @Produce json
// @Param target query string true "目标类型(app/database/directory)"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/targets [get]
func (h *Handler) Targets(c *gin.Context) {
	switch c.Query(`target`) {
	case backupdata.TargetApp:
		rows, err := h.svc.ListAppTargets()
		if err != nil {
			fail(c, `查询应用目标`, err)
			return
		}
		response.Success(c, "操作成功", rows)
	case backupdata.TargetDatabase:
		rows, err := h.svc.ListDatabaseTargets()
		if err != nil {
			fail(c, `查询数据库目标`, err)
			return
		}
		response.Success(c, "操作成功", rows)
	case backupdata.TargetDirectory:
		rows, err := h.svc.ListDirectoryTargets()
		if err != nil {
			fail(c, `查询目录目标`, err)
			return
		}
		response.Success(c, "操作成功", rows)
	default:
		response.BadRequest(c, `不支持的目标类型`)
	}
}

// Stats 概览统计。
//
// @Summary 备份概览统计
// @Description 返回记录总数 / 成功 / 失败 / 总大小 / 最近备份时间
// @Tags backup
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/stats [get]
func (h *Handler) Stats(c *gin.Context) {
	view, err := h.svc.Stats()
	if err != nil {
		fail(c, `查询统计`, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// Backup 发起备份任务。
//
// @Summary 发起备份任务
// @Description 创建后台备份任务并返回任务 ID
// @Tags backup
// @Accept json
// @Produce json
// @Param body body backupdata.BackupCreate true "备份请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/backup [post]
func (h *Handler) Backup(c *gin.Context) {
	var req backupdata.BackupCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	taskId, err := h.svc.CreateBackup(&req)
	if err != nil {
		fail(c, `发起备份`, err)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskId})
}

// Restore 发起恢复任务。
//
// @Summary 发起恢复任务
// @Description 从备份记录恢复目标（应用 / 数据库 / 目录）
// @Tags backup
// @Accept json
// @Produce json
// @Param body body backupdata.RestoreRequest true "恢复请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/restore [post]
func (h *Handler) Restore(c *gin.Context) {
	var req backupdata.RestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	taskId, err := h.svc.CreateRestore(&req)
	if err != nil {
		fail(c, `发起恢复`, err)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskId})
}

// uintQuery 解析 query 中的 uint 参数。
func uintQuery(c *gin.Context, name string) uint {
	v, err := strconv.ParseUint(c.Query(name), 10, 64)
	if err != nil || v == 0 {
		return 0
	}
	return uint(v)
}

// intQuery 解析 query 中的 int 参数（带默认值）。
func intQuery(c *gin.Context, name string, fallback int) int {
	v, err := strconv.Atoi(c.Query(name))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}
