// sysinfo_stream.go 宿主机实时指标 WebSocket 接口：登录态签发票据 + 免登录升级推流。
//
// 浏览器 WebSocket 无法携带 Authorization 头，故与终端 / 日志流同构：
// 登录态接口 `POST /system/metrics_ticket` 签发一次性短时效票据，
// 前端凭票据连接 `GET /system/metrics_stream`，服务端按间隔推送实时指标。
// WS 路由注册在免登录组，但仍置于 EntranceGuard 之后，维持安全入口约束。
package sysinfo

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	"cnb.cool/liuyi178/library/response"
)

// MetricsTicket 实时指标流票据响应。
type MetricsTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
	// IntervalMs 服务端默认推送间隔（毫秒），前端据此做本地节流与展示
	IntervalMs int `json:"interval_ms"`
}

// MetricsTicket 签发实时指标流一次性票据。
//
// @Summary 签发实时指标流票据
// @Description 签发一次性 WebSocket 实时指标票据（60 秒有效）；WS 凭票据连接后服务端按间隔推送指标
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/metrics_ticket [post]
func (h *Handler) MetricsTicket(c *gin.Context) {
	ticket, expires, err := sysinfosvc.IssueMetricsTicket()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", MetricsTicket{
		Ticket:     ticket,
		ExpiresAt:  expires,
		IntervalMs: int(sysinfosvc.DefaultPushInterval.Milliseconds()),
	})
}

// MetricsStream WebSocket 实时指标流（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 宿主机 WebSocket 实时指标流
// @Description 通过一次性票据建立 WebSocket 通道，服务端按间隔推送实时性能指标（首个帧立即下发）
// @Tags system
// @Param ticket query string true "一次性连接票据"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 403 {string} string "票据无效或已过期"
// @Router /system/metrics_stream [get]
func (h *Handler) MetricsStream(c *gin.Context) {
	if err := h.svc.ServeMetricsStream(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应；票据校验失败统一 403
		if c.Writer.Written() {
			return
		}
		if errors.Is(err, sysinfosvc.ErrMetricsTicketInvalid) ||
			errors.Is(err, sysinfosvc.ErrMetricsTicketExpired) {
			response.ErrorResponse(c, 403, err.Error())
			return
		}
		httperr.Internal(c, err)
	}
}

// RegisterPublic 注册免登录路由（实时指标 WebSocket，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`metrics_stream`, h.MetricsStream)
	g.GET(`panel_stream`, h.PanelStream)
}
