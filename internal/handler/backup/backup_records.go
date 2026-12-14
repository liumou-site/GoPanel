// backup_records.go 备份记录接口：分页 / 详情 / 删除 / 下载任务。
package backup

import (
	"errors"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	backupsvc "cnb.cool/liumou178/GoPanel/internal/service/backup"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// Records 备份记录分页列表。
//
// @Summary 备份记录分页列表
// @Description 按类型/状态/触发方式/账号/计划/关键字分页查询备份记录
// @Tags backup
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页条数"
// @Param target_type query string false "目标类型(app/database/directory)"
// @Param status query string false "状态"
// @Param trigger query string false "触发方式(manual/plan)"
// @Param account_id query int false "账号 ID"
// @Param plan_id query int false "计划 ID"
// @Param keyword query string false "关键字"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/records [get]
func (h *Handler) Records(c *gin.Context) {
	query := &backupdata.RecordQuery{
		TargetType: c.Query(`target_type`),
		Status:     c.Query(`status`),
		Trigger:    c.Query(`trigger`),
		Keyword:    strings.TrimSpace(c.Query(`keyword`)),
	}
	query.AccountId = uintQuery(c, `account_id`)
	query.PlanId = uintQuery(c, `plan_id`)
	query.Page = intQuery(c, `page`, 1)
	query.Size = intQuery(c, `size`, 20)
	rows, total, err := h.svc.ListRecords(query)
	if err != nil {
		fail(c, `查询备份记录`, err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// RecordDetail 记录详情（含 manifest）。
//
// @Summary 备份记录详情
// @Description 返回记录全文（含包内元数据清单）
// @Tags backup
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/records/{id} [get]
func (h *Handler) RecordDetail(c *gin.Context) {
	rec, err := h.svc.RecordDetail(pathID(c))
	if err != nil {
		fail(c, `查询记录详情`, err)
		return
	}
	response.Success(c, "操作成功", rec)
}

// RecordDelete 删除记录（含远端对象）。
//
// @Summary 删除备份记录
// @Description 删除记录并同步删除本地 / 各远端账号中的备份对象
// @Tags backup
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/records/{id} [delete]
func (h *Handler) RecordDelete(c *gin.Context) {
	if err := h.svc.DeleteRecord(pathID(c)); err != nil {
		fail(c, `删除备份记录`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// RecordDownload 创建备份包下载后台任务（远端账号的包先由任务拉回本地）。
//
// @Summary 下载备份包（后台任务）
// @Description 创建下载任务：远端账号的包先拉回本地（进度见任务日志），本地账号直接复制；
// @Description 接口立即返回任务 ID，任务成功后从任务中心或进度弹窗凭票据下载
// @Tags backup
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "记录未成功或缺少包文件名"
// @Failure 404 {object} response.Response "记录不存在"
// @Failure 409 {object} response.Response "该记录已有下载任务进行中"
// @Router /backup/records/{id}/download [post]
func (h *Handler) RecordDownload(c *gin.Context) {
	taskID, err := h.svc.RecordDownloadTask(pathID(c))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该备份包已有下载任务进行中，请等待完成`)
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, `备份记录不存在`)
	case errors.Is(err, backupsvc.ErrRecordNotSuccess):
		response.BadRequest(c, `备份记录未成功完成，无法下载`)
	case errors.Is(err, backupsvc.ErrManifestInvalid):
		response.BadRequest(c, `备份记录缺少包文件名，无法下载`)
	default:
		fail(c, `创建备份包下载任务`, err)
	}
}
