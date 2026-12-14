// 已安装应用导出离线安装包：预览 + 组合包打包后台任务（打包可能耗时较长）。
package store

import (
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"errors"
	"net/url"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// InstalledExportPreview 导出预览：应用信息、架构限定与组合包规范文件名。
//
// @Summary 已安装应用导出预览
// @Description 核对已安装应用能否导出为离线安装包，返回导出包限定的架构
// @Description （仅当前宿主机架构）、将打包的镜像清单与组合包规范文件名；
// @Description problems 非空时表示不可导出（原因在 problems 中逐条给出）。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Response{data=service.StoreExportPreview} "操作成功"
// @Failure 404 {object} response.Response "安装记录不存在"
// @Router /store/installed/{id}/export/preview [get]
func (h *Handler) InstalledExportPreview(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	preview, err := h.svc.InstalledExportPreview(uint(id))
	if err != nil {
		exportErrorResponse(c, err, "读取导出预览失败")
		return
	}
	response.Success(c, "操作成功", preview)
}

// InstalledExportPackage 创建离线安装组合包导出后台任务。
//
// @Summary 导出离线安装组合包（后台任务）
// @Description 创建打包任务：docker 应用为 docker save 打包本机实际运行镜像的归档
// @Description + 专用配置（大镜像打包可能耗时数分钟）；binary 应用为工作目录重打包
// @Description + 专用配置（排除变量文件；离线导入的应用直接复用原始安装包）。
// @Description 接口立即返回后台任务 ID，任务成功后从任务中心或进度弹窗下载组合包
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "应用不可导出（镜像缺失 / 文件缺失等）"
// @Failure 404 {object} response.Response "安装记录不存在"
// @Failure 409 {object} response.Response "同一应用已有导出任务进行中"
// @Router /store/installed/{id}/export/package [post]
func (h *Handler) InstalledExportPackage(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	taskID, err := h.svc.InstalledExportPackageTask(uint(id))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "该应用已有导出任务进行中，请等待完成")
	default:
		exportErrorResponse(c, err, "打包离线安装组合包失败")
	}
}

// exportErrorResponse 导出接口的统一错误响应：404（记录不存在）/ 400（不可导出）/ 500
func exportErrorResponse(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, "安装记录不存在")
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, fallback+": "+err.Error())
	}
}

// contentDisposition 附件下载响应头（文件名全部为安全 ASCII 字符，
// filename* 兜底非 ASCII 场景，与 docker 导出口径一致）
func contentDisposition(c *gin.Context, filename string) {
	c.Header(`Content-Disposition`,
		`attachment; filename="`+filename+`"; filename*=UTF-8''`+url.PathEscape(filename))
}
