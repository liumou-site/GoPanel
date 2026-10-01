// Package dnslink dns-go 联动域 gin 路由处理。
//
// 路由注册在 /manager/dns 组（需登录），与前端 frontend/management/src/api/dns.ts
// 一一对应（路径保持旧契约不变，实现改为经 API Key 调用外部 dns-go 服务）：
//
//	GET  config       联动配置概览（地址 / 是否可用 / 密钥打码）
//	GET  records      解析记录列表（host 模糊 / type 过滤 / 分页）
//	POST record_add   新增解析记录（body: domain_id/host/type/value/ttl/status/remark）
//	POST record_edit  更新解析记录（query id + body: value/ttl）
//
// 未配置联动（GOPANEL_DNSGO_BASE_URL / GOPANEL_DNSGO_API_KEY 缺失）时：
// 列表返回空集（页面有「未配置」提示兜底），写操作返回 400 并给出配置指引。
package dnslink

import (
	"strconv"
	"strings"

	dnslinkdata "cnb.cool/liumou.site/GoPanel/internal/model/dnslink"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/handler/params"
	"cnb.cool/liumou.site/GoPanel/internal/response"
	"cnb.cool/liumou.site/GoPanel/internal/service/dnslink"
)

// Handler dns-go 联动域路由处理器。
type Handler struct {
	svc *dnslink.Service // dns-go 联动业务服务（经 API Key 调用外部 dns-go）
}

// New 创建联动处理器。
func New() *Handler {
	return &Handler{svc: dnslink.New()}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`config`, h.Config)
	g.GET(`records`, h.Records)
	g.POST(`record_add`, h.RecordAdd)
	g.POST(`record_edit`, h.RecordEdit)
}

// Config 联动配置概览。
//
// @Summary dns-go 联动配置概览
// @Description 返回 dns-go 服务地址、联动是否可用与打码后的 API Key（不泄露完整密钥）
// @Tags dns
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/dns/config [get]
func (h *Handler) Config(c *gin.Context) {
	baseURL, configured, keyMasked := h.svc.Info()
	response.OK(c, dnslinkdata.ConfigResult{
		BaseURL:    baseURL,
		Configured: configured,
		KeyMasked:  keyMasked,
	})
}

// Records 解析记录列表。
//
// @Summary DNS 解析记录列表
// @Description 经 API Key 联动 dns-go 查询域名解析记录（host 模糊匹配、类型过滤、分页）；未配置联动时返回空列表
// @Tags dns
// @Produce json
// @Param host query string false "主机记录（模糊匹配）"
// @Param type query string false "记录类型 A/AAAA/CNAME/MX/TXT/NS/SRV/PTR"
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Success 200 {object} response.Body "操作成功"
// @Failure 502 {object} response.Body "dns-go 服务调用失败"
// @Router /manager/dns/records [get]
func (h *Handler) Records(c *gin.Context) {
	page := params.Int(c, "page", 0)
	pageSize := params.Int(c, "page_size", 0)
	if pageSize <= 0 {
		pageSize = 20
	}
	records, total, err := h.svc.Records(c.Query("host"), c.Query("type"), page, pageSize)
	if err != nil {
		// 未配置联动时返回空列表（页面按 configured 提示引导配置），其余错误透出
		if strings.Contains(err.Error(), `未配置`) {
			response.OK(c, dnslinkdata.RecordListResult{List: []*dnslinkdata.Record{}, Total: 0, Page: page, Size: pageSize})
			return
		}
		response.Error(c, 502, err.Error())
		return
	}
	response.OK(c, dnslinkdata.RecordListResult{List: records, Total: total, Page: page, Size: pageSize})
}

// RecordAdd 新增解析记录。
//
// @Summary 新增 DNS 解析记录
// @Description 经 API Key 联动 dns-go 新增解析记录（domain_id 为 dns-go 内的域名 ID）
// @Tags dns
// @Accept json
// @Produce json
// @Param body body dnslinkdata.RecordAddRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误 / 联动未配置"
// @Failure 502 {object} response.Body "dns-go 服务调用失败"
// @Router /manager/dns/record_add [post]
func (h *Handler) RecordAdd(c *gin.Context) {
	var req dnslinkdata.RecordAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if req.DomainID == 0 {
		response.BadRequest(c, "域名 ID（domain_id）不能为空")
		return
	}
	if req.Host == `` || req.Type == `` || req.Value == `` {
		response.BadRequest(c, "主机记录、记录类型与记录值均不能为空")
		return
	}
	if err := h.svc.AddRecord(req); err != nil {
		response.Error(c, dnsErrorStatus(err), err.Error())
		return
	}
	response.OK(c, dnslinkdata.OKResult{OK: true})
}

// RecordEdit 更新解析记录。
//
// @Summary 更新 DNS 解析记录
// @Description 经 API Key 联动 dns-go 更新解析记录的记录值与 TTL
// @Tags dns
// @Accept json
// @Produce json
// @Param id query int true "记录 ID"
// @Param body body dnslinkdata.RecordEditRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误 / 联动未配置"
// @Failure 502 {object} response.Body "dns-go 服务调用失败"
// @Router /manager/dns/record_edit [post]
func (h *Handler) RecordEdit(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	var req dnslinkdata.RecordEditRequest
	_ = c.ShouldBindJSON(&req)
	if err := h.svc.EditRecord(id, req.Value, req.TTL); err != nil {
		response.Error(c, dnsErrorStatus(err), err.Error())
		return
	}
	response.OK(c, dnslinkdata.OKResult{OK: true})
}

// dnsErrorStatus 错误 → HTTP 状态码：联动未配置属参数/配置问题（400），其余视为上游失败（502）。
func dnsErrorStatus(err error) int {
	if strings.Contains(err.Error(), `未配置`) {
		return 400
	}
	return 502
}

// atoi 解析十进制整数（非法输入返回 0）。
func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
