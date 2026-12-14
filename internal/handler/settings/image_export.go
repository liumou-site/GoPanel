// image_export.go 系统设置「镜像导出」组：保存目录与保留时长。
package settings

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/imageexport"
)

// imageExportSaveRequest 保存请求；dir 留空表示恢复默认目录。
type imageExportSaveRequest struct {
	Dir            string `json:"dir"`
	RetentionHours int    `json:"retention_hours"`
}

// ImageExportGet 查询镜像导出配置。
//
// @Summary 镜像导出配置查询
// @Description 返回自定义目录、默认目录、生效目录、保留时长与只读权限说明
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/image_export [get]
func (h *Handler) ImageExportGet(c *gin.Context) {
	response.Success(c, "操作成功", imageexport.ViewOf())
}

// ImageExportSave 保存镜像导出配置。
//
// @Summary 保存镜像导出配置
// @Description 自定义保存目录（绝对路径，留空恢复默认）与保留时长（默认 24 小时，上限 720 小时）
// @Tags settings
// @Produce json
// @Param body body imageExportSaveRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "目录不可用或参数非法"
// @Router /manager/settings/image_export [post]
func (h *Handler) ImageExportSave(c *gin.Context) {
	req := &imageExportSaveRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	view, err := imageexport.Save(req.Dir, req.RetentionHours)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}
