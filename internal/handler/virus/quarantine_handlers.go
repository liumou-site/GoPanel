// quarantine_handlers.go 病毒扫描域路由：隔离区与病毒库。
package virus

import (
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// Quarantine 隔离区列表。
//
// @Summary 隔离区
// @Tags virus
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页条数"
// @Param status query string false "状态筛选"
// @Param keyword query string false "路径 / 签名关键字"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/quarantine [get]
func (h *Handler) Quarantine(c *gin.Context) {
	query := &virusdata.QuarantineQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
		Status:   c.Query(`status`),
		Keyword:  c.Query(`keyword`),
	}
	list, total, err := h.svc.QuarantineList(query)
	if err != nil {
		httperr.Failure(c, "查询隔离区失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: list, Total: total, Page: query.Page, PageSize: query.PageSize}))
}

// Restore 还原隔离文件。
//
// @Summary 还原隔离文件
// @Tags virus
// @Produce json
// @Param id path int true "隔离记录 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/quarantine/{id}/restore [post]
func (h *Handler) Restore(c *gin.Context) {
	id, ok := params.ID(c, `id`)
	if !ok {
		response.BadRequest(c, `ID 不合法`)
		return
	}
	if err := h.svc.RestoreQuarantine(id); err != nil {
		virusError(c, err, `还原失败`)
		return
	}
	response.Success(c, "操作成功", virusdata.QuarantineRestoreResponse{Restored: true})
}

// DeleteQuarantine 从隔离区删除文件。
//
// @Summary 删除隔离文件
// @Tags virus
// @Produce json
// @Param id path int true "隔离记录 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/quarantine/{id} [delete]
func (h *Handler) DeleteQuarantine(c *gin.Context) {
	id, ok := params.ID(c, `id`)
	if !ok {
		response.BadRequest(c, `ID 不合法`)
		return
	}
	if err := h.svc.DeleteQuarantine(id); err != nil {
		virusError(c, err, `删除失败`)
		return
	}
	response.Success(c, "操作成功", virusdata.QuarantineDeleteResponse{Deleted: true})
}

// UpdateDefs 在线更新病毒库（异步任务）。
//
// @Summary 更新病毒库
// @Description 容器形态重启 ClamAV 触发 freshclam；宿主机形态执行 freshclam
// @Tags virus
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/defs/update [post]
func (h *Handler) UpdateDefs(c *gin.Context) {
	taskID, err := h.svc.StartDefsUpdate()
	if err != nil {
		virusError(c, err, `更新病毒库失败`)
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}

// UploadDefs 导入离线病毒库（.cvd / .cld）。
//
// @Summary 导入离线病毒库
// @Tags virus
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "病毒库文件（.cvd / .cld）"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/defs/upload [post]
func (h *Handler) UploadDefs(c *gin.Context) {
	header, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, `请选择病毒库文件`)
		return
	}
	file, err := header.Open()
	if err != nil {
		httperr.Failure(c, "读取上传文件失败", err)
		return
	}
	defer func() { _ = file.Close() }()
	if err = h.svc.SaveDefinitionFile(header.Filename, file, header.Size); err != nil {
		virusError(c, err, `导入病毒库失败`)
		return
	}
	response.Success(c, "操作成功", virusdata.QuarantineSaveResponse{Saved: true})
}
