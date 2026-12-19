// bastion_session_io.go 会话旁观的票据与 WebSocket 通道，以及录制回放下载。
package bastion

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// SessionMonitorTicket 为在线会话签发一次性旁观票据（需通过安全码门禁）。
//
// @Summary 签发会话旁观票据
// @Description 为在线会话签发 60 秒有效的旁观票据，随后用该票据建立旁观 WebSocket
// @Tags bastion
// @Produce json
// @Param id path string true "会话号"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/sessions/{id}/monitor [post]
func (h *Handler) SessionMonitorTicket(c *gin.Context) {
	if !h.requireGate(c) {
		return
	}
	view, err := bastion.BastionMonitorTicket(c.Param(`id`))
	if err != nil {
		sessionError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// SessionMonitor 旁观 WebSocket（免登录路由，一次性票据鉴权，只读）。
//
// @Summary 旁观堡垒机会话
// @Description 通过一次性票据建立只读 WebSocket，实时接收目标会话的终端输出
// @Tags bastion
// @Param ticket query string true "一次性旁观票据"
// @Success 101 {string} string "切换为 WebSocket"
// @Router /bastion/session-monitor [get]
func (h *Handler) SessionMonitor(c *gin.Context) {
	if err := bastion.ServeSessionMonitor(c.Writer, c.Request); err != nil {
		if c.Writer.Written() {
			return
		}
		switch {
		case errors.Is(err, bastion.ErrDisabled),
			errors.Is(err, bastion.ErrTicketInvalid),
			errors.Is(err, bastion.ErrTicketExpired):
			response.ErrorResponse(c, 403, err.Error())
		case errors.Is(err, bastion.ErrSessionOffline):
			response.Conflict(c, bastionError(err))
		default:
			response.ServerError(c, bastionError(err))
		}
	}
}

// SessionReplay 下载会话录制文件（asciinema v2 cast，可直接交给播放器）。
//
// @Summary 下载会话录制
// @Description 返回会话的 asciinema v2 录制文件内容（无录制时返回 404）
// @Tags bastion
// @Produce plain
// @Param id path string true "会话号"
// @Success 200 {string} string "录制文件内容"
// @Router /bastion/sessions/{id}/replay [get]
func (h *Handler) SessionReplay(c *gin.Context) {
	rel, err := bastion.BastionSessionReplayPath(c.Param(`id`))
	if err != nil {
		sessionError(c, err)
		return
	}
	rc, err := bastion.ReplayStoreInstance().Open(rel)
	if err != nil {
		response.NotFound(c, `录制文件不存在或已被清理`)
		return
	}
	defer func() { _ = rc.Close() }()

	c.Header(`Content-Type`, `text/plain; charset=utf-8`)
	c.Header(`Content-Disposition`, `inline; filename="`+safeCastName(c.Param(`id`))+`.cast"`)
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

// safeCastName 生成安全的下载文件名（仅保留字母数字与短横线）。
func safeCastName(sessionID string) string {
	var b strings.Builder
	for _, ch := range strings.TrimSpace(sessionID) {
		ok := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '-'
		if ok {
			b.WriteRune(ch)
		}
	}
	if b.Len() == 0 {
		return `session`
	}
	return b.String()
}
