// extra.go 编排增强接口：容器资源使用率 / 容器终端票据与 WebSocket 终端。
package container

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// TerminalTicketRequest 签发容器终端票据请求。
type TerminalTicketRequest struct {
	Container string `json:"container"` // 容器 ID 或名称
}

// TerminalTicket 容器终端票据响应。
type TerminalTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	Name      string `json:"name"`       // 容器名称或 ID
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
}

// ContainerStats 容器资源使用率与网络流量。
//
// @Summary 容器资源使用率与网络流量
// @Description 批量返回容器的 CPU / 内存使用率（docker stats 同口径）、累计收发流量与两次采样差分出的实时速率，并携带悬浮详情原始计数：
// @Description 累计 CPU 时间、系统 CPU 时间、核心数、内存用量 / 缓存 / 限额、网络累计收发字节与收发速率
// @Tags container
// @Produce json
// @Param id query []string true "容器ID或名称（可重复或逗号分隔）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_stats [get]
func (h *Handler) ContainerStats(c *gin.Context) {
	ids := splitIDs(c.QueryArray("id"))
	if len(ids) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	// 单次请求容器数上限：防止一次查询把 Docker API 与 CPU 采样压满。
	const maxContainerStatsIDs = 100
	if len(ids) > maxContainerStatsIDs {
		response.BadRequest(c, "单次最多查询 100 个容器")
		return
	}
	rows, err := h.svc.ContainerStats(ids)
	if err != nil {
		response.ServerError(c, "查询容器资源使用率失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// ContainerSize 容器磁盘占用（按需查询）。
//
// @Summary 容器磁盘占用
// @Description 按需返回容器可写层与含只读层的总大小（inspect with size，守护进程侧统计较慢，勿高频调用）
// @Tags container
// @Produce json
// @Param id query string true "容器ID或名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_size [get]
func (h *Handler) ContainerSize(c *gin.Context) {
	id := strings.TrimSpace(c.Query("id"))
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	size, err := h.svc.ContainerSize(id)
	if err != nil {
		response.ServerError(c, "查询容器磁盘占用失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", size)
}

// splitIDs 展开查询参数中的容器 ID（支持重复 key 与逗号分隔两种写法）。
func splitIDs(raw []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range raw {
		for _, part := range strings.Split(item, `,`) {
			part = strings.TrimSpace(part)
			if strings.Compare(part, ``) == 0 || seen[part] {
				continue
			}
			seen[part] = true
			out = append(out, part)
		}
	}
	return out
}

// TerminalTicket 签发容器终端一次性票据。
//
// @Summary 签发容器终端票据
// @Description 签发一次性 WebSocket 终端票据（60 秒有效）
// @Tags container
// @Produce json
// @Param body body TerminalTicketRequest true "容器ID或名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/terminal_ticket [post]
func (h *Handler) TerminalTicket(c *gin.Context) {
	var req TerminalTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	container := strings.TrimSpace(req.Container)
	if strings.Compare(container, ``) == 0 {
		response.BadRequest(c, "container 参数不能为空")
		return
	}
	ticket, expires, err := containersvc.IssueTerminalTicket(container)
	if err != nil {
		response.ServerError(c, "签发终端票据失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", TerminalTicket{Ticket: ticket, Name: container, ExpiresAt: expires})
}

// Terminal WebSocket 容器终端（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 容器 WebSocket 终端
// @Description 通过一次性票据建立 WebSocket 通道并桥接容器内 sh Shell
// @Tags container
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Router /manager/container/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	if err := h.svc.ServeDockerTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应
		if c.Writer.Written() {
			return
		}
		switch {
		case errors.Is(err, containersvc.ErrTerminalTicketInvalid),
			errors.Is(err, containersvc.ErrTerminalTicketExpired):
			response.ErrorResponse(c, 403, err.Error())
		default:
			response.ErrorResponse(c, 502, "建立终端连接失败: "+err.Error())
		}
	}
}
