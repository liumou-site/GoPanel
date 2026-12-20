// waf_logs.go WAF 审计日志查询 handler（独立文件控制行数）。
package waf

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// Logs 审计日志分页查询。
//
// @Summary 审计日志
// @Description 解析 data/waf/audit 下 coraza 审计日志（Concurrent 格式）
// @Tags waf
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /waf/logs [get]
func (h *Handler) Logs(c *gin.Context) {
	query := &wafdata.WafLogQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
	}
	items, total, err := h.svc.ListLogs(query)
	if err != nil {
		httperr.Failure(c, "查询审计日志失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: items, Total: total, Page: query.Page, PageSize: query.PageSize}))
}
