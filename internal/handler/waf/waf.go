// Package waf WAF 域 gin 路由处理。
//
// 覆盖：引擎状态 / 全局设置 / 自定义规则 / 站点级设置 / 审计日志 /
// 引擎与 CRS 安装。所有接口需登录。
package waf

import (
	"strconv"

	wafdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/waf"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	wafsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/waf"
)

// Handler WAF 域路由处理器。
type Handler struct {
	svc *wafsvc.Service // WAF 业务服务
}

// New 创建 WAF 处理器。
func New(svc *wafsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/status`, h.Status)
	g.GET(`/settings`, h.GetSettings)
	g.PUT(`/settings`, h.SaveSettings)
	g.POST(`/apply`, h.Apply)
	g.POST(`/engine/install`, h.InstallEngine)
	g.POST(`/crs/install`, h.InstallCrs)
	g.GET(`/rules`, h.Rules)
	g.POST(`/rules`, h.CreateRule)
	g.PUT(`/rules/:id`, h.UpdateRule)
	g.DELETE(`/rules/:id`, h.DeleteRule)
	g.GET(`/sites`, h.Sites)
	g.PUT(`/sites/:uuid`, h.SaveSite)
	g.GET(`/logs`, h.Logs)
}

// Status 引擎与规则集状态总览。
//
// @Summary WAF 状态
// @Description 引擎安装状态 / CRS 状态 / 自定义规则数 / 审计日志数
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/status [get]
func (h *Handler) Status(c *gin.Context) {
	status, err := h.svc.Status()
	if err != nil {
		response.ServerError(c, `查询 WAF 状态失败`)
		return
	}
	response.OK(c, status)
}

// GetSettings 全局设置。
//
// @Summary 全局设置
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/settings [get]
func (h *Handler) GetSettings(c *gin.Context) {
	settings, err := h.svc.GetSettings()
	if err != nil {
		response.ServerError(c, `读取 WAF 设置失败`)
		return
	}
	response.OK(c, settings)
}

// SaveSettings 保存全局设置。
//
// @Summary 保存全局设置
// @Description enabled=on/off、mode=detect/block、crs_enabled/audit_enabled/request_body_access=on/off
// @Tags waf
// @Accept json
// @Produce json
// @Param body body wafdata.WafSettingsSave true "全局设置"
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/settings [put]
func (h *Handler) SaveSettings(c *gin.Context) {
	var body wafdata.WafSettingsSave
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	settings, err := h.svc.SaveSettings(&body)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, settings)
}

// Apply 生成规则文件并重载 Web 服务。
//
// @Summary 应用 WAF 配置
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/apply [post]
func (h *Handler) Apply(c *gin.Context) {
	message, err := h.svc.Apply()
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{`message`: message})
}

// InstallEngine 安装 coraza-nginx 引擎（Linux 原生 nginx/openresty）。
//
// @Summary 安装 WAF 引擎
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/engine/install [post]
func (h *Handler) InstallEngine(c *gin.Context) {
	output, err := h.svc.InstallEngine()
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{`output`: output})
}

// InstallCrs 下载安装 OWASP CRS 规则集。
//
// @Summary 安装 OWASP CRS
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/crs/install [post]
func (h *Handler) InstallCrs(c *gin.Context) {
	message, err := h.svc.InstallCrs()
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{`message`: message})
}

// Rules 自定义规则分页列表。
//
// @Summary 自定义规则列表
// @Tags waf
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Param enabled query string false "开关筛选（on/off/all）"
// @Success 200 {object} response.ListEnvelope "操作成功"
// @Router /waf/rules [get]
func (h *Handler) Rules(c *gin.Context) {
	query := &wafdata.WafRuleQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
		Enabled:  c.Query(`enabled`),
	}
	items, total, err := h.svc.CustomRules(query)
	if err != nil {
		response.ServerError(c, `查询自定义规则失败`)
		return
	}
	response.List(c, &response.ListParams{List: items, Total: total, Page: query.Page, Size: query.PageSize})
}

// CreateRule 新增自定义规则。
//
// @Summary 新增自定义规则
// @Tags waf
// @Accept json
// @Produce json
// @Param body body wafdata.WafCustomRuleSave true "规则内容"
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/rules [post]
func (h *Handler) CreateRule(c *gin.Context) {
	var body wafdata.WafCustomRuleSave
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	rule, err := h.svc.SaveCustomRule(0, &body)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, rule)
}

// UpdateRule 更新自定义规则。
//
// @Summary 更新自定义规则
// @Tags waf
// @Accept json
// @Produce json
// @Param id path int true "规则 ID"
// @Param body body wafdata.WafCustomRuleSave true "规则内容"
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/rules/{id} [put]
func (h *Handler) UpdateRule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param(`id`), 10, 64)
	if err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	var body wafdata.WafCustomRuleSave
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	rule, err := h.svc.SaveCustomRule(uint(id), &body)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, rule)
}

// DeleteRule 删除自定义规则。
//
// @Summary 删除自定义规则
// @Tags waf
// @Produce json
// @Param id path int true "规则 ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/rules/{id} [delete]
func (h *Handler) DeleteRule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param(`id`), 10, 64)
	if err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.DeleteCustomRule(uint(id)); err != nil {
		response.ServerError(c, `删除自定义规则失败`)
		return
	}
	response.OK(c, nil)
}

// Sites 站点级 WAF 列表。
//
// @Summary 站点级 WAF 列表
// @Description 全部反向代理站点 + WAF 绑定状态（未绑定跟随全局）
// @Tags waf
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/sites [get]
func (h *Handler) Sites(c *gin.Context) {
	items, err := h.svc.Sites()
	if err != nil {
		response.ServerError(c, `查询站点 WAF 状态失败`)
		return
	}
	response.OK(c, items)
}

// SaveSite 保存站点级 WAF 设置。
//
// @Summary 保存站点级 WAF 设置
// @Tags waf
// @Accept json
// @Produce json
// @Param uuid path string true "站点 uuid"
// @Param body body wafdata.WafSiteSave true "站点设置"
// @Success 200 {object} response.Body "操作成功"
// @Router /waf/sites/{uuid} [put]
func (h *Handler) SaveSite(c *gin.Context) {
	var body wafdata.WafSiteSave
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.SaveSite(c.Param(`uuid`), &body); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, nil)
}

// Logs 审计日志分页查询。
//
// @Summary 审计日志
// @Description 解析 data/waf/audit 下 coraza 审计日志（Concurrent 格式）
// @Tags waf
// @Produce json
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListEnvelope "操作成功"
// @Router /waf/logs [get]
func (h *Handler) Logs(c *gin.Context) {
	query := &wafdata.WafLogQuery{
		Page:     params.Int(c, `page`, 1),
		PageSize: params.Int(c, `size`, 20),
	}
	items, total, err := h.svc.ListLogs(query)
	if err != nil {
		response.ServerError(c, `查询审计日志失败`)
		return
	}
	response.List(c, &response.ListParams{List: items, Total: total, Page: query.Page, Size: query.PageSize})
}
