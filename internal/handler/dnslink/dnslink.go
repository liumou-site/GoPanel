// Package dnslink dns-go 联动域 gin 路由处理。
//
// 路由注册在 /manager/dns 组（需登录），与前端 frontend/management/src/api/dns.ts
// 一一对应：
//
//	GET sources        解析记录数据源列表（dns-go 探测 + 云账号并发校验，带状态与原因）
//	GET config         dns-go 联动配置概览（地址 / 是否可用 / 密钥打码）
//	GET records        解析记录列表（source=dnsgo 默认 / source=account + account + domain）
//	GET record-domains 云平台账号下的域名列表（source=account 查询记录前先选域名）
//
// 记录只读：不提供任何新增 / 编辑 / 删除入口（面板侧统一只读）。
package dnslink

import (
	"strings"

	dnslinkdata "cnb.cool/liumou178/GoPanel/internal/model/dnslink"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/service/dnslink"
)

// Handler dns-go 联动域路由处理器。
type Handler struct {
	svc      *dnslink.Service    // dns-go 联动业务服务（经 API Key 调用外部 dns-go）
	accounts *dnsaccount.Service // DNS 账号服务（云平台数据源）
}

// New 创建联动处理器。
func New(accounts *dnsaccount.Service) *Handler {
	return &Handler{svc: dnslink.New(), accounts: accounts}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`sources`, h.Sources)
	g.GET(`config`, h.Config)
	g.GET(`records`, h.Records)
	g.GET(`record-domains`, h.RecordDomains)
}

// Sources 解析记录数据源列表。
//
// @Summary DNS 解析记录数据源列表
// @Description 聚合 dns-go 联动与已启用云平台账号：逐一真实探测，仅 OK=true 的源可查询
// @Tags dns
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/dns/sources [get]
func (h *Handler) Sources(c *gin.Context) {
	response.Success(c, "操作成功", dnslinkdata.SourcesResult{
		List: dnslink.Sources(c.Request.Context(), h.accounts),
	})
}

// Config 联动配置概览。
//
// @Summary dns-go 联动配置概览
// @Description 返回 dns-go 服务地址、联动是否可用与打码后的 API Key（不泄露完整密钥）
// @Tags dns
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/dns/config [get]
func (h *Handler) Config(c *gin.Context) {
	baseURL, configured, keyMasked := h.svc.Info()
	response.Success(c, "操作成功", dnslinkdata.ConfigResult{
		BaseURL:    baseURL,
		Configured: configured,
		KeyMasked:  keyMasked,
	})
}

// Records 解析记录列表（按数据源分发）。
//
// @Summary DNS 解析记录列表（只读）
// @Description source=dnsgo（默认）：经 API Key 联动 dns-go 查询（host 模糊 / 类型过滤 / 分页）；
// @Description source=account：查询云平台账号域名下的解析记录（account + domain 必填，
// @Description host 内存模糊过滤、type 内存精确过滤、分页内存切片）。
// @Description 两种数据源的返回项都带 domain（所属主域名）与 full_domain（拼接后的完整子域名）。
// @Tags dns
// @Produce json
// @Param source query string false "数据源：dnsgo（默认）/ account"
// @Param account query string false "DNS 账号 UUID（source=account 时必填）"
// @Param domain query string false "域名（source=account 时必填）"
// @Param host query string false "主机记录（模糊匹配）"
// @Param type query string false "记录类型 A/AAAA/CNAME/MX/TXT/NS/SRV/PTR"
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 502 {object} response.Response "上游服务调用失败"
// @Router /manager/dns/records [get]
func (h *Handler) Records(c *gin.Context) {
	query := dnslinkdata.RecordQuery{
		Source:   c.Query(`source`),
		Account:  c.Query(`account`),
		Domain:   c.Query(`domain`),
		Host:     c.Query(`host`),
		Type:     c.Query(`type`),
		Page:     params.Int(c, "page", 1),
		PageSize: params.Int(c, "page_size", 20),
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 {
		query.PageSize = 20
	}
	if strings.EqualFold(query.Source, `account`) {
		h.accountRecords(c, query)
		return
	}
	h.dnsgoRecords(c, query)
}

// dnsgoRecords dns-go 源：透传 host 模糊 / 类型 / 分页，映射为统一视图
func (h *Handler) dnsgoRecords(c *gin.Context, query dnslinkdata.RecordQuery) {
	records, total, err := h.svc.Records(query.Host, query.Type, query.Page, query.PageSize)
	if err != nil {
		// 未配置联动时返回空列表（页面按数据源状态提示引导），其余错误透出
		if strings.Contains(err.Error(), `未配置`) {
			response.Success(c, "操作成功", dnslinkdata.RecordPage{List: []dnslinkdata.RecordView{}, Page: query.Page, Size: query.PageSize})
			return
		}
		response.ErrorResponse(c, 502, err.Error())
		return
	}
	list := make([]dnslinkdata.RecordView, 0, len(records))
	for _, item := range records {
		if item == nil {
			continue
		}
		// 上游缺 full_domain 时按同一规则兜底；domain 缺省取完整域名反推
		fullDomain := item.FullDomain
		if strings.Compare(fullDomain, ``) == 0 {
			fullDomain = dnslinkdata.FullDomainOf(item.Host, item.DomainName)
		}
		domain := item.DomainName
		if strings.Compare(domain, ``) == 0 {
			domain = dnslinkdata.DomainOf(fullDomain)
		}
		list = append(list, dnslinkdata.RecordView{
			Domain:     domain,
			FullDomain: fullDomain,
			Host:       item.Host,
			Type:       item.Type,
			Value:      item.Value,
			TTL:        item.TTL,
			Status:     item.Status,
			Remark:     item.Remark,
		})
	}
	response.Success(c, "操作成功", dnslinkdata.RecordPage{List: list, Total: total, Page: query.Page, Size: query.PageSize})
}

// accountRecords 云平台源：账号 + 域名必填，类型内存过滤，分页内存切片
func (h *Handler) accountRecords(c *gin.Context, query dnslinkdata.RecordQuery) {
	if strings.Compare(query.Account, ``) == 0 || strings.Compare(query.Domain, ``) == 0 {
		response.BadRequest(c, `云平台数据源需同时指定账号（account）与域名（domain）`)
		return
	}
	records, err := h.accounts.ListRecords(c.Request.Context(), query.Account, query.Domain, query.Host)
	if err != nil {
		response.ErrorResponse(c, 502, err.Error())
		return
	}
	filtered := make([]dnsaccount.DNSRecordItem, 0, len(records))
	for _, item := range records {
		if strings.Compare(query.Type, ``) != 0 && !strings.EqualFold(item.Type, query.Type) {
			continue
		}
		filtered = append(filtered, item)
	}
	total := len(filtered)
	start := (query.Page - 1) * query.PageSize
	if start > total {
		start = total
	}
	end := start + query.PageSize
	if end > total {
		end = total
	}
	list := make([]dnslinkdata.RecordView, 0, end-start)
	for _, item := range filtered[start:end] {
		domain := item.Domain
		if strings.Compare(domain, ``) == 0 {
			domain = query.Domain
		}
		list = append(list, dnslinkdata.RecordView{
			ID: item.ID, Domain: domain, FullDomain: dnslinkdata.FullDomainOf(item.Host, domain),
			Host: item.Host, Type: item.Type,
			Value: item.Value, TTL: item.TTL, Status: item.Status, Remark: item.Remark,
		})
	}
	response.Success(c, "操作成功", dnslinkdata.RecordPage{List: list, Total: int64(total), Page: query.Page, Size: query.PageSize})
}

// RecordDomains 云平台账号下的域名列表。
//
// @Summary 云平台账号域名列表
// @Description 列出 DNS 账号在云厂商侧的域名（zone），供解析记录查询选择
// @Tags dns
// @Produce json
// @Param account query string true "DNS 账号 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 502 {object} response.Response "云厂商接口调用失败"
// @Router /manager/dns/record-domains [get]
func (h *Handler) RecordDomains(c *gin.Context) {
	uuid := c.Query(`account`)
	if strings.Compare(uuid, ``) == 0 {
		response.BadRequest(c, `缺少 account 参数`)
		return
	}
	domains, err := h.accounts.ListDomains(c.Request.Context(), uuid)
	if err != nil {
		response.ErrorResponse(c, 502, err.Error())
		return
	}
	if domains == nil {
		domains = []string{}
	}
	response.Success(c, "操作成功", dnslinkdata.DomainListResult{Domains: domains})
}
