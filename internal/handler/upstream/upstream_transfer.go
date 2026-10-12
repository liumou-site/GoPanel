// upstream_transfer.go 上游批量导入 / 导出与导入模板下载。
//
// 格式为 CSV（UTF-8 BOM，Excel/WPS 可直接打开编辑）；导出与模板的列布局
// 一致（见 service 层 transfer.go），导入按「上游名称」去重——同名已存在
// 整组跳过，不覆盖既有配置。
package upstream

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	upsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/upstream"
)

// csvUTF8BOM Excel 识别 UTF-8 中文表头所需的字节序标记。
var csvUTF8BOM = []byte{0xEF, 0xBB, 0xBF}

// writeCSV 组装 CSV 附件响应（BOM + Content-Disposition）。
func writeCSV(c *gin.Context, filename string, rows [][]string) {
	var buf bytes.Buffer
	buf.Write(csvUTF8BOM)
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(rows); err != nil {
		response.ServerError(c, "生成 CSV 失败: "+err.Error())
		return
	}
	w.Flush()
	disposition := `attachment; filename="` + filename + `"; filename*=UTF-8''` + url.PathEscape(filename)
	c.Header(`Content-Disposition`, disposition)
	c.Data(http.StatusOK, `text/csv; charset=utf-8`, buf.Bytes())
}

// Export 导出全部上游及其节点（CSV 附件）。
//
// @Summary 导出上游
// @Description 导出全部上游组与后端节点为 CSV（每行一个节点，组字段写在每组首行）
// @Tags upstream
// @Produce text/csv
// @Success 200 {string} string "CSV 附件下载"
// @Router /upstream/export [get]
func (h *Handler) Export(c *gin.Context) {
	rows, err := h.svc.ExportRows()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "导出上游失败")
		return
	}
	writeCSV(c, `gopanel-upstreams.csv`, rows)
}

// ImportTemplate 下载导入模板（CSV 附件，含填写示例）。
//
// @Summary 下载上游导入模板
// @Description 下载 CSV 导入模板（表头 + 示例行，说明组字段沿用规则）
// @Tags upstream
// @Produce text/csv
// @Success 200 {string} string "CSV 附件下载"
// @Router /upstream/import_template [get]
func (h *Handler) ImportTemplate(c *gin.Context) {
	writeCSV(c, `gopanel-upstream-import-template.csv`, upsvc.ImportTemplateRows())
}

// Import 批量导入上游（上传 CSV，同名已存在整组跳过）。
//
// @Summary 导入上游
// @Description 上传按模板填写的 CSV 批量创建上游与节点；同名上游已存在时整组跳过，返回创建/跳过/失败统计
// @Tags upstream
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "按模板填写的 CSV 文件"
// @Success 200 {object} response.Body "操作成功（data 为导入统计）"
// @Router /upstream/import [post]
func (h *Handler) Import(c *gin.Context) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的 CSV 文件")
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.ServerError(c, "读取上传文件失败: "+err.Error())
		return
	}
	defer func() { _ = f.Close() }()
	if fh.Size > importMaxBytes {
		response.BadRequest(c, "文件过大（上限 "+strconv.Itoa(importMaxBytes>>20)+" MB）")
		return
	}
	result, err := h.svc.Import(f)
	if err != nil {
		response.BadRequest(c, "导入失败: "+err.Error())
		return
	}
	response.OK(c, result)
}

// importMaxBytes 导入文件大小上限（2MB，纯文本足够数千行）。
const importMaxBytes = 2 << 20
