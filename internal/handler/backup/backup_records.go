// backup_records.go 备份记录接口：分页 / 详情 / 删除 / 下载。
package backup

import (
	"os"
	"path/filepath"
	"strings"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/response"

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
// @Success 200 {object} response.Body "操作成功"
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
	response.OK(c, gin.H{`rows`: rows, `total`: total})
}

// RecordDetail 记录详情（含 manifest）。
//
// @Summary 备份记录详情
// @Description 返回记录全文（含包内元数据清单）
// @Tags backup
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /backup/records/{id} [get]
func (h *Handler) RecordDetail(c *gin.Context) {
	rec, err := h.svc.RecordDetail(pathID(c))
	if err != nil {
		fail(c, `查询记录详情`, err)
		return
	}
	response.OK(c, rec)
}

// RecordDelete 删除记录（含远端对象）。
//
// @Summary 删除备份记录
// @Description 删除记录并同步删除本地 / 各远端账号中的备份对象
// @Tags backup
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /backup/records/{id} [delete]
func (h *Handler) RecordDelete(c *gin.Context) {
	if err := h.svc.DeleteRecord(pathID(c)); err != nil {
		fail(c, `删除备份记录`, err)
		return
	}
	response.OK(c, nil)
}

// RecordDownload 下载备份包（本地直接流式发送；远端先落缓存再发送）。
//
// @Summary 下载备份包
// @Description 远端账号的包先下载到本地缓存目录，再以附件形式下发
// @Tags backup
// @Produce octet-stream
// @Param id path int true "记录 ID"
// @Success 200 {file} file "备份包"
// @Router /backup/records/{id}/download [get]
func (h *Handler) RecordDownload(c *gin.Context) {
	rec, err := h.svc.RecordDetail(pathID(c))
	if err != nil {
		fail(c, `查询记录详情`, err)
		return
	}
	localPath, err := h.svc.MaterializeRecord(rec, filepath.Join(`data`, `backup`, `download`))
	if err != nil {
		fail(c, `获取备份包`, err)
		return
	}
	if _, statErr := os.Stat(localPath); statErr != nil {
		response.NotFound(c, `备份包不存在或已过期`)
		return
	}
	name := rec.FileName
	if strings.Compare(name, ``) == 0 {
		name = filepath.Base(localPath)
	}
	c.FileAttachment(localPath, name)
}
