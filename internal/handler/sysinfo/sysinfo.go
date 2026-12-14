// Package sysinfo 宿主机运行环境与实时性能域 gin 路由处理。
//
// 迁移自 backend/handler/system.go：REST 风格，
// 语义与旧接口一一对应（环境/指标/概览/监听端口）。
package sysinfo

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	"cnb.cool/liuyi178/library/response"
)

// Handler 系统信息域路由处理器。
type Handler struct {
	svc *sysinfo.Service // 系统信息业务服务（运行环境/实时指标/监听端口）
}

// New 创建系统信息处理器。
func New(svc *sysinfo.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	h.RegisterRead(g)
	// 实时指标流票据：登录态签发，前端凭票据连接免登录的 metrics_stream
	g.POST(`metrics_ticket`, h.MetricsTicket)
}

// RegisterRead 只注册只读端点（环境 / 指标 / 概览 / 端口）。
//
// 主链 Register 的只读子集：实时指标 WebSocket 端点由 RegisterPublic
// （免登录、票据鉴权）承担，登录链上不重复注册同一路径。
func (h *Handler) RegisterRead(g *gin.RouterGroup) {
	g.GET(`environment`, h.Environment)
	g.GET(`metrics`, h.Metrics)
	g.GET(`overview`, h.Overview)
	g.GET(`ports`, h.Ports)
	// 主程序自身运行信息（只读；经节点前缀访问时为该节点面板进程）
	g.GET(`panel`, h.Panel)
}

// RegisterAgent 注册 agent 链端点（只读 + 实时指标 WebSocket）。
//
// 供子节点 agent 链复用：主节点把系统指标 REST 与实时指标 WS 反代到节点时，
// 需要只读接口、票据签发与 WS 推流三个能力。鉴权由 agent 链的 NodeTokenAuth
// 整体承担（X-Node-Token，见 middleware/nodeauth.go）；WS 侧仍是「目标节点
// 签票据、目标节点核销」：浏览器先经反代 REST 取票据，再凭票据经反代 WS 连接，
// 票据不跨节点流转。
func (h *Handler) RegisterAgent(g *gin.RouterGroup) {
	h.RegisterRead(g)
	g.POST(`metrics_ticket`, h.MetricsTicket)
	g.GET(`metrics_stream`, h.MetricsStream)
	// 主程序运行信息实时流：票据与指标流共用（同一次性票据，二选一流连接）
	g.GET(`panel_stream`, h.PanelStream)
}

// Environment 运行环境信息。
//
// @Summary 运行环境信息
// @Description 返回宿主机运行环境：操作系统与发行版、内核版本、CPU 架构与型号、逻辑核心数、主机名、出口 IP 与网卡、容器/物理机判定与开机时长
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/environment [get]
func (h *Handler) Environment(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.Environment())
}

// Metrics 实时性能指标。
//
// @Summary 实时性能指标
// @Description 返回实时性能数据：系统负载、CPU/内存/交换分区使用率、各挂载点硬盘使用率、网络累计收发流量（汇总与各网卡）、NVIDIA GPU 利用率/显存/温度/功耗
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/metrics [get]
func (h *Handler) Metrics(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.Metrics())
}

// Overview 环境与性能概览。
//
// @Summary 仪表盘总览
// @Description 一次返回运行环境信息与实时性能指标（仪表盘首页使用）
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/overview [get]
func (h *Handler) Overview(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.Overview())
}

// Ports 监听端口列表。
//
// @Summary 监听端口列表
// @Description 返回宿主机监听端口（端口号、协议、监听地址与关联进程），支持按协议筛选与关键字过滤
// @Tags system
// @Produce json
// @Param protocol query string false "协议 tcp/tcp6/udp/udp6/all"
// @Param keyword query string false "关键字过滤"
// @Success 200 {object} response.Response "操作成功"
// @Router /system/ports [get]
func (h *Handler) Ports(c *gin.Context) {
	protocol := strings.TrimSpace(c.Query("protocol"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	response.Success(c, "操作成功", h.svc.PortsOverview(protocol, keyword))
}
