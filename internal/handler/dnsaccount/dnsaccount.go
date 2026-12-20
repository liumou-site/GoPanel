// Package dnsaccount 云平台 DNS 账号域 gin 路由处理。
//
// 迁移自 backend/handler/dns_account.go：REST 风格，
// 语义与旧接口一一对应（列表/厂商元信息/新增/编辑/删除）。
package dnsaccount

import (
	"errors"
	"strings"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liuyi178/library/response"
)

// Handler DNS 账号域路由处理器。
type Handler struct {
	svc *dnsaccount.Service // DNS 账号业务服务（账号 CRUD/厂商元信息）
}

// New 创建 DNS 账号处理器。
func New(svc *dnsaccount.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.GET(`providers`, h.Providers)
	g.GET(`conn/settings`, h.ConnSettings)
	g.POST(``, h.Add)
	g.POST(`test`, h.Test)
	g.POST(`conn/check/:id`, h.CheckOne)
	g.POST(`conn/check`, h.CheckAll)
	g.PUT(`conn/settings`, h.ConnSettingsSave)
	g.PUT(`/:id`, h.Edit)
	g.DELETE(`/:id`, h.Delete)
}

// Index 分页查询账号。
//
// @Summary DNS 账号列表
// @Description 分页查询 DNS 服务商账号
// @Tags dnsaccount
// @Produce json
// @Param keyword query string false "名称/厂商关键字"
// @Param provider query string false "厂商"
// @Param enabled query string false "启用状态(on/off)"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /dnsaccount [get]
func (h *Handler) Index(c *gin.Context) {
	query := &dnsaccountdata.QueryRequest{
		Keyword: c.Query("keyword"),
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
	}
	if provider := c.Query("provider"); strings.Compare(provider, ``) != 0 {
		query.Provider = &provider
	}
	if enabled := enum.Switch(c.Query("enabled")); enabled.Valid() {
		query.Enabled = &enabled
	}
	rows, total, err := h.svc.List(query)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询 DNS 账号失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// Providers 支持的 DNS 厂商元信息。
//
// @Summary DNS 服务商列表
// @Description 返回支持的 DNS 服务商（阿里云 DNS / DNSPod / Cloudflare / 华为云 DNS / Namecheap 等）
// @Tags dnsaccount
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount/providers [get]
func (h *Handler) Providers(c *gin.Context) {
	items := dnsaccount.Providers()
	certs := dnsaccount.CertProviders()
	response.Success(c, "操作成功", dnsaccountdata.ProvidersResult{
		List:          items,
		Total:         len(items),
		CertProviders: certs,
	})
}

// Add 新增账号。
//
// @Summary 新增 DNS 账号
// @Description 新增 DNS 服务商账号（密钥加密落库）
// @Tags dnsaccount
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount [post]
func (h *Handler) Add(c *gin.Context) {
	in := &dnsaccount.Input{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.Create(in)
	if err != nil {
		if errors.Is(err, dnsaccount.ErrInvalidInput) ||
			errors.Is(err, dnsaccount.ErrConflict) ||
			errors.Is(err, dnsaccount.ErrCredentialMissing) {
			response.BadRequest(c, dnsAccountError(err))
			return
		}
		response.ServerError(c, "新增 DNS 账号失败: "+dnsAccountError(err))
		return
	}
	response.Success(c, "操作成功", view)
}

// Edit 编辑账号（凭据留空沿用原值）。
//
// @Summary 编辑 DNS 账号
// @Description 按 ID 更新 DNS 服务商账号
// @Tags dnsaccount
// @Produce json
// @Param id path int true "账号ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	in := &dnsaccount.Input{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.Update(uuid, in)
	if err != nil {
		switch {
		case errors.Is(err, dnsaccount.ErrInvalidInput),
			errors.Is(err, dnsaccount.ErrConflict),
			errors.Is(err, dnsaccount.ErrCredentialMissing):
			response.BadRequest(c, dnsAccountError(err))
		case errors.Is(err, dnsaccount.ErrNotFound):
			response.NotFound(c, dnsAccountError(err))
		default:
			response.ServerError(c, "更新 DNS 账号失败: "+dnsAccountError(err))
		}
		return
	}
	response.Success(c, "操作成功", view)
}

// Delete 删除账号。
//
// @Summary 删除 DNS 账号
// @Description 按 ID 删除 DNS 服务商账号
// @Tags dnsaccount
// @Produce json
// @Param id path int true "账号ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(uuid); err != nil {
		if errors.Is(err, dnsaccount.ErrNotFound) {
			response.NotFound(c, dnsAccountError(err))
			return
		}
		response.ServerError(c, "删除 DNS 账号失败: "+dnsAccountError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// dnsAccountError 把 DNS 账号服务错误翻译为统一提示。
func dnsAccountError(err error) string {
	switch {
	case errors.Is(err, dnsaccount.ErrNotFound):
		return `DNS 账号不存在，请刷新后重试`
	case errors.Is(err, dnsaccount.ErrConflict):
		return `DNS 账号名称已存在`
	case errors.Is(err, dnsaccount.ErrCredentialMissing):
		return `缺少 API 凭据（阿里云/DNSPod/华为云需 AccessKey + Secret，Cloudflare/NameSilo 需 API Token）`
	case errors.Is(err, dnsaccount.ErrInvalidInput):
		return `参数不合法（名称与厂商必填）`
	}
	return httperr.Reason(err)
}

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
