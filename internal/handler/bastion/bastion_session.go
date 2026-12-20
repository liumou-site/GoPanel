// bastion_session.go 堡垒机会话路由：在线列表 / 历史记录 / 详情 / 强制下线。
//
// 会话的「旁观」与「录制回放」因涉及 WebSocket 与文件流，另见 bastion_session_io.go。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// registerSessionRoutes 注册会话相关路由（由 Register 调用）。
func (h *Handler) registerSessionRoutes(g *gin.RouterGroup) {
	g.GET(`live-sessions`, h.SessionOnline)
	g.GET(`sessions`, h.SessionIndex)
	g.GET(`sessions/:id`, h.SessionDetail)
	g.POST(`sessions/:id/close`, h.SessionClose)
	g.POST(`sessions/:id/monitor`, h.SessionMonitorTicket)
	g.GET(`sessions/:id/replay`, h.SessionReplay)
}

// SessionOnline 在线会话列表（实时，来自进程内注册表）。
//
// @Summary 堡垒机在线会话
// @Description 返回当前进行中的 SSH 会话（含旁观人数与空闲时长）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/live-sessions [get]
func (h *Handler) SessionOnline(c *gin.Context) {
	response.Success(c, "操作成功", bastion.SessionOnlineListResult{List: bastion.BastionSessionOnline()})
}

// SessionIndex 历史会话分页查询。
//
// @Summary 堡垒机会话记录
// @Description 分页查询历史会话（支持状态、操作者、主机、时间区间与关键字过滤）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /bastion/sessions [get]
func (h *Handler) SessionIndex(c *gin.Context) {
	req := &bastiondata.SessionQuery{
		Username: strings.TrimSpace(c.Query(`username`)),
		Status:   strings.TrimSpace(c.Query(`status`)),
		Keyword:  strings.TrimSpace(c.Query(`keyword`)),
		From:     uint(atoi(c, `from`)),
		To:       uint(atoi(c, `to`)),
		Page:     atoi(c, `page`),
		Size:     atoi(c, `size`),
	}
	if hostUuid := strings.TrimSpace(c.Query(`host_uuid`)); strings.Compare(hostUuid, ``) != 0 {
		req.HostUuid = hostUuid
	}
	req.Normalize()
	rows, total, err := bastion.BastionSessionList(req)
	if err != nil {
		httperr.Failure(c, "查询会话记录失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// SessionDetail 会话详情。
//
// @Summary 堡垒机会话详情
// @Description 按会话号查询会话（在线会话优先取内存实时状态）
// @Tags bastion
// @Produce json
// @Param id path string true "会话号"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/sessions/{id} [get]
func (h *Handler) SessionDetail(c *gin.Context) {
	view, err := bastion.BastionSessionGet(c.Param(`id`))
	if err != nil {
		sessionError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// SessionClose 强制下线（仅对在线会话生效）。
//
// @Summary 强制下线堡垒机会话
// @Description 向在线会话投递断开信号，终端会在下一次事件收敛时结束并留痕
// @Tags bastion
// @Produce json
// @Param id path string true "会话号"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/sessions/{id}/close [post]
func (h *Handler) SessionClose(c *gin.Context) {
	if !h.requireGate(c) {
		return
	}
	if err := bastion.BastionSessionClose(c.Param(`id`)); err != nil {
		sessionError(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// sessionError 统一映射会话相关错误。
func sessionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, bastion.ErrSessionNotFound):
		response.NotFound(c, bastionError(err))
	case errors.Is(err, bastion.ErrSessionOffline), errors.Is(err, bastion.ErrInvalidInput):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, bastionError(err))
	}
}
