// upstream_node_transfer.go 后端节点批量导入 / 导出与导入模板下载。
//
// 与上游导入导出（upstream_transfer.go）同一份 CSV 口径：UTF-8 BOM，
// Excel/WPS 可直接打开编辑；导出只含人工维护字段（自动检测/派生值如在线
// 状态、绑定上游数不进表），导出文件可原样回灌作为备份恢复手段。
package upstream

import (
	"strconv"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
	"cnb.cool/liuyi178/library/response"
)

// NodeExport 导出全部后端节点（CSV 附件）。
//
// @Summary 导出后端节点
// @Description 导出全部后端节点资源为 CSV（仅人工维护字段；在线状态等自动检测值不入表）
// @Tags upstream
// @Produce text/csv
// @Success 200 {string} string "CSV 附件下载"
// @Router /upstream/nodes/export [get]
func (h *Handler) NodeExport(c *gin.Context) {
	rows, err := h.svc.NodeExportRows()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "导出后端节点失败")
		return
	}
	writeCSV(c, `gopanel-upstream-nodes.csv`, rows)
}

// NodeImportTemplate 下载节点导入模板（CSV 附件，含填写示例）。
//
// @Summary 下载后端节点导入模板
// @Description 下载 CSV 导入模板（表头 + 示例行，说明状态取值与留空默认规则）
// @Tags upstream
// @Produce text/csv
// @Success 200 {string} string "CSV 附件下载"
// @Router /upstream/nodes/import_template [get]
func (h *Handler) NodeImportTemplate(c *gin.Context) {
	writeCSV(c, `gopanel-upstream-node-import-template.csv`, upsvc.NodeImportTemplateRows())
}

// NodeImport 批量导入后端节点（上传 CSV，同名节点按文件内容覆盖）。
//
// @Summary 导入后端节点
// @Description 上传按模板填写的 CSV 回灌后端节点资源；同名节点已存在时按文件内容覆盖更新（保持既有绑定），返回创建/更新/失败统计
// @Tags upstream
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "按模板填写的 CSV 文件"
// @Success 200 {object} response.Response "操作成功（data 为导入统计）"
// @Router /upstream/nodes/import [post]
func (h *Handler) NodeImport(c *gin.Context) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的 CSV 文件")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	defer func() { _ = f.Close() }()
	if fh.Size > importMaxBytes {
		response.BadRequest(c, "文件过大（上限 "+strconv.Itoa(importMaxBytes>>20)+" MB）")
		return
	}
	result, err := h.svc.NodeImport(f)
	if err != nil {
		response.BadRequest(c, "导入失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}
