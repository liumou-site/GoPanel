// Package backup 全量数据导出/导入域 gin 路由处理。
package backup

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/backup"
)

// Handler 备份域路由处理器。
type Handler struct{}

// New 创建备份处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`export`, h.Export)
	g.POST(`import`, h.Import)
}

// Export 导出全量数据（ZIP 附件：data/ + config/config.toml）。
//
// @Summary 导出全量数据
// @Description 打包面板运行期数据（sqlite、证书、上传）与配置文件为 ZIP，供迁移/恢复
// @Tags backup
// @Produce json
// @Success 200 {object} string "ZIP 附件下载"
// @Router /backup/export [get]
func (h *Handler) Export(c *gin.Context) {
	data, err := backup.ExportZip()
	if err != nil {
		response.ServerError(c, "导出数据失败: "+err.Error())
		return
	}
	c.Header(`Content-Disposition`,
		`attachment; filename="gopanel-data.zip"; filename*=UTF-8''`+url.PathEscape(backup.ArchiveName()))
	c.Data(http.StatusOK, `application/zip`, data)
}

// Import 导入全量数据（上传 ZIP，解压覆盖后需重启面板生效）。
//
// @Summary 导入全量数据
// @Description 上传此前导出的 ZIP，解压覆盖运行期数据与配置；导入后需重启面板
// @Tags backup
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "此前导出的 gopanel-data-*.zip"
// @Success 200 {object} response.Body "操作成功"
// @Router /backup/import [post]
func (h *Handler) Import(c *gin.Context) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的 ZIP 备份文件")
		return
	}
	f, err := fh.Open()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "读取上传文件失败")
		return
	}
	defer func() { _ = f.Close() }()
	if err := backup.ImportZip(f); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{
		"message": "数据已导入，重启面板后生效",
		"restart": true,
	})
}
