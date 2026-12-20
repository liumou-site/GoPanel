// logs.go 容器 / 编排日志接口：REST 拉取参数装配 + WS 流票据与推流。
//
// REST（container_logs / compose_logs）一次性拉取，支持 tail / since / until /
// timestamps；实时追踪（follow）走 WS 流：登录态签发一次性票据（logs_ticket），
// 凭票据连接 log_stream 后下发 JSON 配置，服务端持续推流，同一连接可切换配置。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// LogStreamTicket 日志流票据响应。
type LogStreamTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}

// boolQuery 解析布尔型查询参数（1/true/yes/on 均为真）。
func boolQuery(c *gin.Context, key string) bool {
	switch strings.ToLower(strings.TrimSpace(c.Query(key))) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

// logQueryFromQuery 把查询参数装配为日志查询结构体（target 为容器 ID 或项目名）。
func logQueryFromQuery(c *gin.Context, logType, target string) containerdata.LogQuery {
	return containerdata.LogQuery{
		Type:       logType,
		Container:  target,
		Compose:    target,
		Tail:       intQuery(c, `tail`, 200),
		Since:      strings.TrimSpace(c.Query(`since`)),
		Until:      strings.TrimSpace(c.Query(`until`)),
		Timestamps: boolQuery(c, `timestamps`),
	}
}

// LogsTicket 签发日志流一次性票据。
//
// @Summary 签发容器日志流票据
// @Description 签发一次性 WebSocket 日志流票据（60 秒有效；日志配置在 WS 内下发，可随时切换）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/logs_ticket [post]
func (h *Handler) LogsTicket(c *gin.Context) {
	ticket, expires, err := containersvc.IssueLogStreamTicket()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", LogStreamTicket{Ticket: ticket, ExpiresAt: expires})
}

// LogStream WebSocket 日志流（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 容器 / 编排 WebSocket 日志流
// @Description 通过一次性票据建立 WebSocket 通道，下发 JSON 配置（type/container/compose/tail/since/until/timestamps/follow）后持续接收日志帧（start/line/error/end）
// @Tags container
// @Param ticket query string true "一次性连接票据"
// @Success 101 {string} string "切换为 WebSocket"
// @Router /manager/container/log_stream [get]
func (h *Handler) LogStream(c *gin.Context) {
	if err := h.svc.ServeLogStream(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应
		if c.Writer.Written() {
			return
		}
		switch {
		case errors.Is(err, containersvc.ErrLogStreamTicketInvalid),
			errors.Is(err, containersvc.ErrLogStreamTicketExpired):
			response.ErrorResponse(c, 403, err.Error())
		default:
			response.ErrorResponse(c, 502, "建立日志流连接失败: "+err.Error())
		}
	}
}
