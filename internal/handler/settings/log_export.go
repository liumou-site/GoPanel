// log_export.go 系统设置 - 运行日志：查看日志目录现状 + 一键导出 ZIP。
//
// 面向「出问题了要给人看」的场景：面板跑在用户自己的机器上，日志文件在
// 宿主机 /var/log/gopanel，让用户开终端 scp 是伪需求。这里给出两个端点：
// 状态查询（目录、轮转上限、收录文件清单）与导出（ZIP 流式下载）。
// 打包与脱敏逻辑在 internal/service/logexport，本文件只做 HTTP。
package settings

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	logexportsvc "cnb.cool/liumou178/GoPanel/internal/service/logexport"
)

// registerLogExport 注册运行日志路由（挂在 /manager/settings 下）。
func (h *Handler) registerLogExport(g *gin.RouterGroup) {
	g.GET(`/log_export`, h.LogExportState)
	g.GET(`/log_export/download`, h.LogExportDownload)
}

// LogExportState 查询日志目录现状与本次导出的收录清单。
//
// @Summary 运行日志状态
// @Description 返回日志目录、轮转上限、日志级别，以及本次导出会收录的文件与未收录原因
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/log_export [get]
func (h *Handler) LogExportState(c *gin.Context) {
	response.Success(c, "操作成功", logexportsvc.StatusNow())
}

// LogExportDownload 导出运行日志 ZIP（附件下载，流式写出）。
//
// @Summary 导出运行日志
// @Description 打包日志目录中的主日志与最近若干份历史（含专用日志），逐行脱敏后以 ZIP 附件返回
// @Tags settings
// @Produce application/zip
// @Success 200 {object} string "ZIP 附件下载"
// @Failure 500 {object} response.Response "打包失败"
// @Router /manager/settings/log_export/download [get]
func (h *Handler) LogExportDownload(c *gin.Context) {
	st := logexportsvc.StatusNow()
	name := logexportsvc.ArchiveBaseName() + `.zip`
	c.Header(`Content-Type`, `application/zip`)
	c.Header(`Content-Disposition`,
		`attachment; filename="`+name+`"; filename*=UTF-8''`+url.PathEscape(name))
	c.Header(`Cache-Control`, `no-store`)
	// 先落头再写包：中途出错时状态码已发出，只能中断连接
	// （前端会看到下载失败，不会静默存下一个残缺包）
	c.Status(http.StatusOK)
	// 个别文件读取失败只跳过（包内 README 已列出全部计划收录项），不影响整包下载
	if _, _, err := logexportsvc.WriteZip(c.Writer, st); err != nil {
		_ = c.Error(err)
	}
}
