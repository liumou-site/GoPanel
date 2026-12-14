// Package certificate 证书域 gin 路由处理。
//
// 迁移自 backend/handler/certificate.go：REST 风格，
// 语义与旧接口一一对应（列表/概览/选项/详情/签发/编辑/续期/删除/下载/ACME/续签设置）。
package certificate

import (
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	"github.com/gin-gonic/gin"

	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liuyi178/library/response"
)

// Handler 证书域路由处理器。
type Handler struct {
	svc *sslsvc.Service // 证书业务服务（签发/续期/ACME/下载）
}

// New 创建证书处理器。
func New(svc *sslsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.GET(`status`, h.Status)
	g.GET(`options`, h.Options)
	g.GET(`ca`, h.CADownload)
	g.GET(`cas`, h.CAs)
	g.GET(`renew-settings`, h.RenewSettings)
	g.POST(`renew-settings`, h.RenewSettingsSave)
	g.POST(`renew-check`, h.RenewCheck)
	g.POST(`acme`, h.IssueACME)
	g.POST(`import`, h.Import)
	g.GET(`/:id`, h.View)
	g.POST(``, h.Issue)
	g.PUT(`/:id`, h.Edit)
	g.POST(`/:id/renew`, h.Renew)
	g.POST(`/:id/renew-acme`, h.RenewACME)
	g.DELETE(`/:id`, h.Delete)
	g.GET(`/:id/download`, h.Download)
	g.GET(`/:id/export`, h.Export)
}

// payload 签发/编辑请求体。
type payload struct {
	*sslsvc.Input        // 内嵌证书签发/编辑输入（域名、密钥算法、有效期等）
	DomainsText   string `json:"domains_text"` // 域名列表文本（换行或逗号分隔，前端编辑用）
}

// Index 分页查询证书列表。
//
// @Summary 证书列表
// @Description 分页查询已签发与托管的 SSL 证书
// @Tags certificate
// @Produce json
// @Param keyword query string false "关键字"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /certificate [get]
func (h *Handler) Index(c *gin.Context) {
	query := &certificatedata.QueryRequest{
		Keyword: strings.TrimSpace(c.Query("keyword")),
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
	}
	if source := strings.TrimSpace(c.Query("source")); strings.Compare(source, ``) != 0 {
		query.Source = &source
	}
	rows, total, err := h.svc.List(query)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询证书列表失败")
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// Status 证书概览。
//
// @Summary 证书模块状态
// @Description 返回证书模块可用性（私有 CA 是否就绪、ACME 是否可用等）
// @Tags certificate
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate/status [get]
func (h *Handler) Status(c *gin.Context) {
	view, err := h.svc.Status()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取证书概览失败")
		return
	}
	response.Success(c, "操作成功", view)
}

// Options 证书下拉选项。
//
// @Summary 证书选项
// @Description 返回签发证书可选参数（密钥算法、有效期、可选域名来源等）
// @Tags certificate
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate/options [get]
func (h *Handler) Options(c *gin.Context) {
	rows, err := h.svc.Options()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取证书列表失败")
		return
	}
	response.Success(c, "操作成功", certificatedata.ListResult{List: rows, Total: len(rows)})
}
