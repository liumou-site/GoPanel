// Package proxy 反向代理域 gin 路由处理。
//
// 迁移自 backend/handler/proxy.go：REST 风格路由，
// 语义与旧接口一一对应（列表/新增/编辑/删除/详情），
// 并扩展网站管理能力：服务状态/默认服务设置/配置预览导出。
package proxy

import (
	"errors"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	proxysvc "cnb.cool/liumou178/GoPanel/internal/service/proxy"
	"cnb.cool/liuyi178/library/response"
)

// Handler 反向代理域路由处理器。
type Handler struct {
	svc *proxysvc.Service // 反向代理业务服务（增删改查/上游绑定/配置预览）
}

// New 创建反向代理处理器。
func New(svc *proxysvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	// 静态路由先于 :id 注册，避免与参数路由冲突
	g.GET(`/server-status`, h.ServerStatus)
	g.POST(`/server-default`, h.SetServerDefault)
	g.GET(`/targets`, h.Targets)
	g.GET(`/capabilities`, h.Capabilities)
	g.POST(`/scan`, h.Scan)
	g.GET(``, h.Index)
	g.POST(`/preview`, h.Preview)
	g.POST(``, h.Add)
	g.GET(`/:id`, h.View)
	g.GET(`/:id/gateway`, h.GatewayDetail)
	g.GET(`/:id/config`, h.PreviewConfig)
	g.PUT(`/:id`, h.Edit)
	g.POST(`/:id/toggle`, h.Toggle)
	g.DELETE(`/:id`, h.Delete)
}

// payload 新增/编辑反向代理请求体（代理字段内含 upstream_uuid 单上游绑定）。
type payload struct {
	proxydata.ReverseProxy                          // 内嵌反向代理配置（名称/域名/监听端口/路径/上游绑定等）
	AuthUsers              []proxydata.SiteAuthUser `json:"auth_users"` // 授权用户行（密码明文，落库前由服务端加密；编辑留空表示沿用原密码）
}

// encodeAuthUsers 把请求中的授权用户行编码为模型存储形态（JSON 字符串，密码明文待服务端加密）
func (p *payload) encodeAuthUsers() error {
	raw, err := proxydata.EncodeAuthUsers(p.AuthUsers)
	if err != nil {
		return err
	}
	p.ReverseProxy.AuthUsers = raw
	return nil
}

// Index 分页查询反向代理列表。
//
// @Summary 反向代理列表
// @Description 分页查询反向代理配置，支持按名称 / 类型 / 状态 / 落盘目标服务筛选
// @Tags proxy
// @Produce json
// @Param name query string false "代理名称"
// @Param type query string false "类型（reverse/static/sub_site/tcp_udp）"
// @Param status query string false "状态（enabled/disabled）"
// @Param deploy_target query string false "落盘目标键精确匹配（如 caddy@native / openresty@docker:openresty）"
// @Param like_name query string false "名称模糊匹配"
// @Param like_domain query string false "域名模糊匹配"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /proxy [get]
func (h *Handler) Index(c *gin.Context) {
	req := &proxydata.QueryRequest{
		Name:         strPtr(c.Query("name")),
		Type:         strPtr(c.Query("type")),
		Status:       strPtr(c.Query("status")),
		LikeName:     c.Query("like_name"),
		LikeDomain:   c.Query("like_domain"),
		DeployTarget: strPtr(c.Query("deploy_target")),
		Page:         params.Int(c, "page", 0),
		Size:         params.Int(c, "size", 0),
	}
	req.Normalize()
	rows, total, err := h.svc.List(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询反向代理列表失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// Add 新增网站。
//
// @Summary 新增网站
// @Description 创建站点并立即渲染写盘到目标服务（body 可带 deploy_target 指定目标键，留空自动选择首个运行中且可写的服务），写盘失败撤销建站
// @Tags proxy
// @Accept json
// @Produce json
// @Param body body proxy.payload true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /proxy [post]
func (h *Handler) Add(c *gin.Context) {
	var p payload
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := p.encodeAuthUsers(); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Create(&p.ReverseProxy); err != nil {
		proxyError(c, err, "新增网站失败")
		return
	}
	response.Success(c, "操作成功", proxydata.CreateResult{Uuid: p.Uuid})
}

// Edit 编辑网站。
//
// @Summary 编辑网站
// @Description 按 ID 更新反向代理配置与上游绑定
// @Tags proxy
// @Accept json
// @Produce json
// @Param id path int true "代理ID"
// @Param body body proxy.payload true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /proxy/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	var p payload
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := p.encodeAuthUsers(); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Update(uuid, &p.ReverseProxy); err != nil {
		proxyError(c, err, "更新网站失败")
		return
	}
	response.Success(c, "操作成功", nil)
}

// Delete 删除反向代理。
//
// @Summary 删除反向代理
// @Description 按 ID 删除反向代理配置
// @Tags proxy
// @Produce json
// @Param id path int true "代理ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /proxy/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(uuid); err != nil {
		httperr.Failure(c, "删除反向代理失败", err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// View 查看反向代理详情。
//
// @Summary 反向代理详情
// @Description 按 ID 查询反向代理配置及其上游绑定
// @Tags proxy
// @Produce json
// @Param id path int true "代理ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 404 {object} response.Response "代理不存在"
// @Router /proxy/{id} [get]
func (h *Handler) View(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	m, upstream, err := h.svc.View(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "反向代理不存在")
			return
		}
		httperr.Failure(c, "查询反向代理详情失败", err)
		return
	}
	response.Success(c, "操作成功", proxydata.ViewResult{Proxy: m, Upstream: upstream})
}

// GatewayDetail 查看网站当前 Web 网关服务详情与进程性能。
//
// @Summary 网站网关服务详情
// @Description 返回站点落盘目标的版本、运行方式、PID、CPU / 内存 / 运行时长与连接数
// @Tags proxy
// @Produce json
// @Param id path int true "代理ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 404 {object} response.Response "代理不存在"
// @Router /proxy/{id}/gateway [get]
func (h *Handler) GatewayDetail(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	detail, err := h.svc.GatewayDetail(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "反向代理不存在")
			return
		}
		_ = c.Error(err)
		httperr.Failure(c, "查询 Web 网关服务详情失败", err)
		return
	}
	response.Success(c, "操作成功", detail)
}

func strPtr(s string) *string { return &s }

// proxyError 按业务错误映射 HTTP 响应。
//
// 带业务错误码的错误（落盘目标不可用一类）优先：文案由 service 层给出，
// 比 handler 更清楚「哪个服务、哪个目录」，handler 只选状态码。
// 目标类是「环境没准备好」而不是「请求写错了」，用 409 比 400 更贴切 ——
// 前端能据此把提示渲染成「先去装/启动服务」而不是「改改表单再提交」。
func proxyError(c *gin.Context, err error, fallback string) {
	var coded *berrors.Error
	if errors.As(err, &coded) {
		_ = c.Error(errors.New(coded.Detail())) // 日志留原始原因
		switch coded.Code {
		case berrors.CodeSiteTargetNotInstalled, berrors.CodeSiteTargetNotRunning,
			berrors.CodeSiteTargetNotWritable, berrors.CodeSiteTargetMissing,
			berrors.CodeSiteRootMissing, berrors.CodeSiteRootNotMounted:
			response.ErrorResponse(c, 409, coded.Error())
			return
		case berrors.CodeSiteApplyFailed:
			_ = c.Error(coded)
			response.ServerError(c, httperr.Reason(coded))
			return
		}
		response.BadRequest(c, coded.Error())
		return
	}
	switch {
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, "反向代理不存在")
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "代理名称不能为空")
	case errors.Is(err, berrors.ErrConflict):
		response.BadRequest(c, "代理名称已存在")
	case errors.Is(err, berrors.ErrDomainConflict):
		response.BadRequest(c, "该域名与监听端口的路径已存在代理")
	case errors.Is(err, berrors.ErrUpstreamNotFound):
		response.BadRequest(c, "绑定的上游不存在")
	default:
		// 未归类错误记录原始原因，并返回脱敏后的具体失败原因。
		httperr.Failure(c, fallback, err)
	}
}
