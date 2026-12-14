// terminal_session_handlers.go 数据库终端增强 REST：在线会话、实例内库名、快捷命令。
//
// 全部挂在 Handler.Register 的登录态组内，主节点与 agent 链自动同时生效；
// 会话注册表在目标节点进程内，前端 nodeScoped 前缀会把请求路由到该节点。
package database

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
	"cnb.cool/liuyi178/library/response"
)

// registerTerminalExtra 注册终端增强端点。
func (h *Handler) registerTerminalExtra(g *gin.RouterGroup) {
	g.GET(`terminal/sessions`, h.TerminalSessions)
	g.POST(`terminal/sessions/close_all`, h.TerminalSessionsCloseAll)
	g.POST(`terminal/sessions/:sid/close`, h.TerminalSessionClose)
	g.GET(`:id/terminal/databases`, h.TerminalDatabases)
	h.registerQuickCommandRoutes(g)
}

// TerminalSessions 在线终端会话列表。
//
// @Summary 在线数据库终端会话列表
// @Description 列出当前节点进程内登记的终端会话（含实例、来源、开始/最近活动与连接状态）
// @Tags database
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /database/terminal/sessions [get]
func (h *Handler) TerminalSessions(c *gin.Context) {
	response.Success(c, "操作成功", dbservice.TerminalSessionViews())
}

// TerminalSessionClose 强制关闭单个终端会话。
//
// @Summary 强制关闭终端会话
// @Description 结束指定会话并关闭其 PTY，已连接的浏览器会收到 4404 关闭码
// @Tags database
// @Produce json
// @Param sid path string true "会话号"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "会话不存在"
// @Router /database/terminal/sessions/{sid}/close [post]
func (h *Handler) TerminalSessionClose(c *gin.Context) {
	sid := strings.TrimSpace(c.Param(`sid`))
	if strings.Compare(sid, ``) == 0 {
		response.BadRequest(c, `会话号不能为空`)
		return
	}
	if err := dbservice.CloseTerminalSession(sid); err != nil {
		if errors.Is(err, dbservice.ErrTerminalSessionNotFound) {
			response.BadRequest(c, err.Error())
			return
		}
		respondDatabaseError(c, err, `关闭终端会话失败`)
		return
	}
	response.Success(c, "操作成功", nil)
}

// TerminalSessionsCloseAll 强制关闭全部终端会话。
//
// @Summary 强制关闭全部终端会话
// @Description 结束当前节点全部终端会话，返回关闭数量
// @Tags database
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /database/terminal/sessions/close_all [post]
func (h *Handler) TerminalSessionsCloseAll(c *gin.Context) {
	response.Success(c, "操作成功", database.TerminalCloseAllResponse{Closed: dbservice.CloseAllTerminalSessions()})
}

// TerminalDatabases 直读实例内真实库名（终端切换库下拉）。
//
// @Summary 实例内数据库列表
// @Description 直连实例读取可切换的库名（MySQL/PostgreSQL/MongoDB 过滤系统库，Redis 返回 0..15 库编号），不依赖面板库记录
// @Tags database
// @Produce json
// @Param id path string true "实例UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "连接实例失败"
// @Router /database/{id}/terminal/databases [get]
func (h *Handler) TerminalDatabases(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	names, err := h.svc.ListTerminalDatabases(uuid)
	if err != nil {
		respondDatabaseError(c, err, `读取实例库列表失败`)
		return
	}
	response.Success(c, "操作成功", database.DBTerminalDatabasesView{Databases: names})
}
