// Package port 主机监听端口域 gin 路由处理。
//
// 迁移自 backend/handler/port.go：REST 风格，
// 语义与旧接口一一对应（监听端口列表 / 详情）。
package port

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
	"cnb.cool/liumou178/GoPanel/internal/service/port"
	"cnb.cool/liuyi178/library/response"
)

// Handler 端口域路由处理器。
type Handler struct {
	svc *port.PortService // 端口业务服务（监听端口列表/详情查询）
}

// New 创建端口处理器。
func New(svc *port.PortService) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`list`, h.List)
	g.GET(`detail`, h.Detail)
	g.GET(`net-speed`, h.NetSpeed)
	g.POST(`release`, h.Release)
}

// List 监听端口列表（含防火墙放行状态）。
//
// @Summary 主机监听端口列表
// @Description 返回主机上处于监听状态的端口及其关联信息（端口号、协议、监听地址、进程号、进程路径），并标注该端口在防火墙中是否已放行；支持协议 / 暴露 / 防火墙放行 / 用户 / 关键字多条件组合筛选
// @Tags port
// @Produce json
// @Param protocol query string false "协议筛选 tcp/udp，留空为全部"
// @Param expose query string false "暴露筛选：exposed=对外暴露 / local=仅本机，留空为全部"
// @Param firewall query string false "防火墙筛选：ok=已放行 / unprotected=未放行 / allowed / denied / unknown / disabled / none，留空为全部"
// @Param user query string false "进程所属用户精确匹配（如 root）；unowned=未关联进程，留空为全部"
// @Param keyword query string false "关键字筛选：端口 / 监听地址 / 进程名 / 进程路径 / 用户"
// @Success 200 {object} response.Response "操作成功"
// @Router /port/list [get]
func (h *Handler) List(c *gin.Context) {
	query := &port.Query{
		Protocol: strings.TrimSpace(c.Query("protocol")),
		Keyword:  strings.TrimSpace(c.Query("keyword")),
		Expose:   strings.TrimSpace(c.Query("expose")),
		Firewall: strings.TrimSpace(c.Query("firewall")),
		User:     strings.TrimSpace(c.Query("user")),
	}
	response.Success(c, "操作成功", h.svc.List(query))
}

// NetSpeed 进程实时网速。
//
// @Summary 进程实时网速
// @Description 按 PID 聚合返回当前有流量的进程的上传 / 下载速度（TCP，基于 ss 逐连接字节计数差值）
// @Tags port
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /port/net-speed [get]
func (h *Handler) NetSpeed(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.NetSpeed())
}

// Detail 监听端口详情。
//
// @Summary 监听端口详情
// @Description 返回指定端口 + 协议的详细信息，并附带命中的防火墙规则列表
// @Tags port
// @Produce json
// @Param port query int true "端口号（1~65535）"
// @Param protocol query string false "协议 tcp/udp"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "端口号不合法"
// @Failure 404 {object} response.Response "未找到该监听端口"
// @Router /port/detail [get]
func (h *Handler) Detail(c *gin.Context) {
	portNum, err := strconv.Atoi(strings.TrimSpace(c.Query("port")))
	if err != nil || portNum <= 0 || portNum > 65535 {
		response.BadRequest(c, "端口号不合法，取值范围 1~65535")
		return
	}
	protocol := strings.TrimSpace(c.Query("protocol"))
	detail := h.svc.Detail(protocol, portNum)
	if detail.Port == nil {
		response.NotFound(c, "未找到该监听端口")
		return
	}
	response.Success(c, "操作成功", detail)
}

// Release 一键放行监听端口（联动防火墙）。
//
// @Summary 放行端口（联动防火墙）
// @Description 在已启用的防火墙实现上为指定端口 + 协议补一条入站 allow 规则；已放行时幂等返回（existed=true，不重复下发）
// @Tags port
// @Produce json
// @Param port body int true "端口号（1~65535）"
// @Param protocol body string false "协议 tcp/udp（缺省 tcp）"
// @Success 200 {object} response.Response{data=port.ReleaseResult} "操作成功"
// @Failure 400 {object} response.Response "端口不合法 / 当前防火墙不支持规则管理"
// @Failure 403 {object} response.Response "权限不足，无法修改防火墙规则"
// @Failure 500 {object} response.Response "防火墙操作失败"
// @Router /port/release [post]
func (h *Handler) Release(c *gin.Context) {
	form := struct {
		Port     int    `json:"port"`
		Protocol string `json:"protocol"`
	}{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch result, err := h.svc.Release(form.Protocol, form.Port); {
	case err == nil:
		response.Success(c, "操作成功", result)
	case errors.Is(err, port.ErrPortInvalid):
		response.BadRequest(c, "端口号不合法，取值范围 1~65535；协议需为 tcp 或 udp")
	case errors.Is(err, port.ErrNoFirewall):
		response.BadRequest(c, "当前环境未检测到可用的防火墙（firewalld / ufw / nftables / iptables）")
	case errors.Is(err, port.ErrUnsupported):
		response.BadRequest(c, "当前防火墙实现不支持规则管理，请手动放行该端口")
	case isPermissionError(err):
		response.ErrorResponse(c, http.StatusForbidden, firewallHint(err))
	default:
		httperr.Internal(c, err)
	}
}

// isPermissionError 是否为权限不足类错误（缺 root / CAP_NET_ADMIN）。
func isPermissionError(err error) bool {
	return errors.Is(err, firewallsvc.ErrPermission) || errors.Is(err, firewallsvc.ErrReadOnly)
}

// firewallHint 权限不足时的可操作提示：把「缺什么」带到前端。
func firewallHint(err error) string {
	return "权限不足，无法修改防火墙规则：" + err.Error()
}
