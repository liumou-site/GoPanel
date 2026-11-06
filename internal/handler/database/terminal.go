// terminal.go 数据库实例终端入口：可用性探测、票据签发与 WebSocket 通道。
//
// 与容器终端同构：浏览器 WS 无法携带 Authorization 头，因此先经登录态接口
// 签发一次性短时效票据，WS 端点只认票据（挂在免登录组，但仍受 EntranceGuard 约束）。
package database

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liumou178/GoPanel/internal/response"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
)

// registerTerminal 注册实例终端路由（随 Handler.Register 同时覆盖主节点与 agent 链）。
func (h *Handler) registerTerminal(g *gin.RouterGroup) {
	g.GET(`:id/terminal/probe`, h.TerminalProbe)
	g.POST(`:id/terminal_ticket`, h.TerminalTicket)
	h.registerTerminalExtra(g)
}

// RegisterTerminalWS 注册免登录 WebSocket 端点（一次性票据鉴权）。
//
// 与 Register 分开：WS 端点必须挂在免登录链上（浏览器升级请求带不了令牌），
// agent 链侧则由 NodeTokenAuth 鉴权后同样挂这个端点，主节点凭目标节点票据反代。
func (h *Handler) RegisterTerminalWS(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
}

// TerminalProbe 实例终端可用性探测。
//
// @Summary 实例终端可用性探测
// @Description 返回该实例能否在面板内直接打开命令行终端，以及自动登录将使用的客户端（mysql/psql/redis-cli/mongosh）
// @Tags database
// @Produce json
// @Param id path string true "实例UUID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 404 {object} response.Body "实例不存在"
// @Router /database/{id}/terminal/probe [get]
func (h *Handler) TerminalProbe(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	probe, err := h.svc.TerminalProbe(uuid)
	if err != nil {
		respondDatabaseError(c, err, "探测终端失败")
		return
	}
	response.OK(c, probe)
}

// TerminalTicket 签发实例终端一次性票据。
//
// @Summary 签发实例终端票据
// @Description 使用实例已保存的凭据签发一次性 WebSocket 终端票据（60 秒有效）；传入 session_id 时重连附着到既有终端会话，会话失效自动降级为新建
// @Tags database
// @Accept json
// @Produce json
// @Param id path string true "实例UUID"
// @Param body body database.DBTerminalTicketRequest false "重连会话号（首次连接可省略）"
// @Success 200 {object} response.Body "操作成功"
// @Failure 404 {object} response.Body "实例不存在"
// @Router /database/{id}/terminal_ticket [post]
func (h *Handler) TerminalTicket(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	var req database.DBTerminalTicketRequest
	// 兼容旧前端不带 body 的 POST
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, "参数错误")
			return
		}
	}
	ticket, err := h.svc.IssueTerminal(uuid, &req)
	if err != nil {
		respondDatabaseError(c, err, "签发终端票据失败")
		return
	}
	response.OK(c, ticket)
}

// Terminal WebSocket 数据库终端（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 实例 WebSocket 终端
// @Description 通过一次性票据建立 WebSocket 通道，桥接宿主机 PTY 或容器内数据库命令行客户端（凭据自动登录）
// @Tags database
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 403 {string} string "票据无效或已过期"
// @Router /database/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	if err := dbservice.ServeTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应
		if c.Writer.Written() {
			return
		}
		switch {
		case errors.Is(err, dbservice.ErrTerminalTicketInvalid),
			errors.Is(err, dbservice.ErrTerminalTicketExpired):
			response.Error(c, http.StatusForbidden, err.Error())
		default:
			response.Error(c, http.StatusBadGateway, "建立终端连接失败: "+err.Error())
		}
	}
}
