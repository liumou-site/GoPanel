// Package backup 全量数据导出/导入域 gin 路由处理。
//
// 导出与导入都不再同步执行：两者都要处理整个 data/（上限 1GB），
// 远超前端 15 秒的请求超时，同步跑必然「前端超时、服务端还在改数据」。
// 现在统一走任务中心：
//
//	POST /backup/export   创建导出任务 → 返回 task_id
//	GET  /backup/download 任务成功后凭 ID 下载产物 ZIP
//	POST /backup/import   上传包落临时文件 → 创建导入任务 → 返回 task_id
//
// 前端读任务日志文件（<任务ID>_data.task）即可看到逐文件进度。
package backup

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"

	"github.com/gin-gonic/gin"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/backup"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
	taskartifact "cnb.cool/liumou_site/Panel/GoPanel/internal/service/taskartifact"
)

// Handler 备份域路由处理器。
type Handler struct{}

// New 创建备份处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST(`export`, h.Export)
	g.GET(`download`, h.Download)
	g.POST(`import`, h.Import)
}

// Export 创建全量数据导出后台任务。
//
// @Summary 导出全量数据（后台任务）
// @Description 创建后台导出任务并立即返回 task_id：打包 data/ 与 config/config.toml 为 ZIP，
// @Description 逐文件进度写任务日志文件（<task_id>_data.task，前端实时渲染）；
// @Description 任务成功后调 /backup/download?task_id=… 下载产物（保留 24 小时）
// @Tags backup
// @Produce json
// @Success 200 {object} response.Body "操作成功（返回 task_id）"
// @Failure 409 {object} response.Body "已有导出任务进行中"
// @Router /backup/export [post]
func (h *Handler) Export(c *gin.Context) {
	taskID, err := backup.ExportTask()
	switch {
	case err == nil:
		response.OK(c, gin.H{"task_id": taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有导出任务进行中，请等待其完成")
	default:
		response.ServerError(c, "创建导出任务失败: "+err.Error())
	}
}

// Download 下载导出产物（任务成功后调用）。
//
// @Summary 下载导出产物
// @Description 凭导出任务的 task_id 下载 ZIP 产物；产物保留 24 小时后自动回收
// @Tags backup
// @Produce octet-stream
// @Param task_id query string true "导出任务 ID"
// @Success 200 {object} string "ZIP 附件下载"
// @Failure 404 {object} response.Body "任务不存在 / 尚未产出"
// @Router /backup/download [get]
func (h *Handler) Download(c *gin.Context) {
	taskID := c.Query(`task_id`)
	if taskID == `` {
		response.BadRequest(c, "task_id 不能为空")
		return
	}
	// 任务必须存在且已成功，才允许取包（否则会暴露半成品文件）
	m, err := tasksvc.Svc.Get(taskID)
	if err != nil {
		response.NotFound(c, "任务不存在")
		return
	}
	if m.Operate != taskdata.OperateExport || m.Status != taskdata.StatusSuccess {
		response.BadRequest(c, "该任务尚未成功完成，无法下载")
		return
	}
	path := taskartifact.Path(m.Id, taskdata.TypeData, backup.ExportExt)
	if !taskartifact.Exists(m.Id, taskdata.TypeData, backup.ExportExt) {
		response.NotFound(c, "导出产物已过期或不存在（产物保留 24 小时）")
		return
	}
	c.Header(`Content-Disposition`,
		`attachment; filename="gopanel-data.zip"; filename*=UTF-8''`+url.PathEscape(backup.ArchiveName()))
	// 大包交给 net/http 流式发送，不经进程内存
	c.File(path)
}

// Import 上传全量数据包并创建导入后台任务。
//
// @Summary 导入全量数据（后台任务）
// @Description 上传 ZIP 包（落临时文件，不占内存）后创建后台导入任务并返回 task_id；
// @Description 解压进度写任务日志文件，完成后需重启面板生效
// @Tags backup
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "此前导出的 gopanel-data-*.zip"
// @Success 200 {object} response.Body "操作成功（返回 task_id）"
// @Failure 409 {object} response.Body "已有导入任务进行中"
// @Router /backup/import [post]
func (h *Handler) Import(c *gin.Context) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的 ZIP 备份文件")
		return
	}
	if fh.Size > backup.ImportMaxBytes {
		response.BadRequest(c, fmt.Sprintf("导入包过大（上限 %d 字节）", backup.ImportMaxBytes))
		return
	}
	src, err := fh.Open()
	if err != nil {
		response.ServerError(c, "读取上传文件失败")
		return
	}
	defer func() { _ = src.Close() }()
	// 上传流先落临时文件：任务在后台按需流式解包，不把整个包读进内存
	tmp, err := os.CreateTemp(``, `gopanel-import-*.zip`)
	if err != nil {
		response.ServerError(c, "创建临时文件失败: "+err.Error())
		return
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		response.ServerError(c, "保存上传文件失败: "+err.Error())
		return
	}
	_ = tmp.Close()

	// 临时文件的所有权交给任务：任务结束后自行删除。这里**不能**用 defer 删 ——
	// 请求一返回 defer 就执行，后台任务还没开始读包就被删掉了。
	taskID, err := backup.ImportTask(tmpPath)
	switch {
	case err == nil:
		response.OK(c, gin.H{
			"task_id": taskID,
			"message": "数据导入任务已创建，完成后重启面板生效",
			"restart": true,
		})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		_ = os.Remove(tmpPath)
		response.Conflict(c, "已有导入任务进行中，请等待其完成")
	default:
		_ = os.Remove(tmpPath)
		response.ServerError(c, "创建导入任务失败: "+err.Error())
	}
}
