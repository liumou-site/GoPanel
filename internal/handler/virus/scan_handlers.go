// scan_handlers.go 病毒扫描域路由：发起扫描与扫描记录查询。
package virus

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// StartScan 发起扫描（异步任务）。
//
// @Summary 发起病毒扫描
// @Description 创建后台扫描任务，立即返回任务 ID 与扫描记录 ID
// @Tags virus
// @Accept json
// @Produce json
// @Param body body virus.ScanRequest true "扫描目标"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/scan [post]
func (h *Handler) StartScan(c *gin.Context) {
	req := &virusdata.ScanRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		response.BadRequest(c, `参数格式不正确`)
		return
	}
	result, err := h.svc.StartScan(req)
	if err != nil {
		virusError(c, err, `发起扫描失败`)
		return
	}
	response.Success(c, "操作成功", result)
}

// Scans 扫描记录列表。
//
// @Summary 扫描记录
// @Tags virus
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页条数"
// @Param status query string false "状态筛选"
// @Param source query string false "来源筛选"
// @Param keyword query string false "目标路径关键字"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/scans [get]
func (h *Handler) Scans(c *gin.Context) {
	query := &virusdata.ScanQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
		Status:   c.Query(`status`),
		Source:   c.Query(`source`),
		Keyword:  c.Query(`keyword`),
	}
	list, total, err := h.svc.Scans(query)
	if err != nil {
		httperr.Failure(c, "查询扫描记录失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: list, Total: total, Page: query.Page, PageSize: query.PageSize}))
}

// ScanDetail 扫描详情（记录 + 命中清单）。
//
// @Summary 扫描详情
// @Tags virus
// @Produce json
// @Param id path int true "扫描记录 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/scans/{id} [get]
func (h *Handler) ScanDetail(c *gin.Context) {
	id, ok := params.ID(c, `id`)
	if !ok {
		response.BadRequest(c, `ID 不合法`)
		return
	}
	detail, err := h.svc.ScanDetail(id)
	if err != nil {
		virusError(c, err, `读取扫描详情失败`)
		return
	}
	response.Success(c, "操作成功", detail)
}

// Findings 命中记录列表。
//
// @Summary 命中记录
// @Tags virus
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页条数"
// @Param scan_id query int false "按扫描记录筛选"
// @Param keyword query string false "路径 / 签名关键字"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/findings [get]
func (h *Handler) Findings(c *gin.Context) {
	query := &virusdata.FindingQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
		Keyword:  c.Query(`keyword`),
	}
	if raw := c.Query(`scan_id`); raw != `` {
		if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
			query.ScanId = uint(v)
		}
	}
	list, total, err := h.svc.Findings(query)
	if err != nil {
		httperr.Failure(c, "查询命中记录失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: list, Total: total, Page: query.Page, PageSize: query.PageSize}))
}
