// Package port 主机监听端口域 gin 路由处理。
//
// 迁移自 backend/handler/port.go：REST 风格，
// 语义与旧接口一一对应（监听端口列表 / 详情）。
package port

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/port"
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
// @Success 200 {object} response.Body "操作成功"
// @Router /port/list [get]
func (h *Handler) List(c *gin.Context) {
	query := &port.Query{
		Protocol: strings.TrimSpace(c.Query("protocol")),
		Keyword:  strings.TrimSpace(c.Query("keyword")),
		Expose:   strings.TrimSpace(c.Query("expose")),
		Firewall: strings.TrimSpace(c.Query("firewall")),
		User:     strings.TrimSpace(c.Query("user")),
	}
	response.OK(c, h.svc.List(query))
}

// NetSpeed 进程实时网速。
//
// @Summary 进程实时网速
// @Description 按 PID 聚合返回当前有流量的进程的上传 / 下载速度（TCP，基于 ss 逐连接字节计数差值）
// @Tags port
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /port/net-speed [get]
func (h *Handler) NetSpeed(c *gin.Context) {
	response.OK(c, h.svc.NetSpeed())
}

// Detail 监听端口详情。
//
// @Summary 监听端口详情
// @Description 返回指定端口 + 协议的详细信息，并附带命中的防火墙规则列表
// @Tags port
// @Produce json
// @Param port query int true "端口号（1~65535）"
// @Param protocol query string false "协议 tcp/udp"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "端口号不合法"
// @Failure 404 {object} response.Body "未找到该监听端口"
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
	response.OK(c, detail)
}
