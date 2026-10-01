// Package notify 站内消息通知域 gin 路由处理。
//
// 前端轮询模型：页面挂载后定时拉 /notify/unread 显示角标，点开抽屉时拉
// /notify/messages 全量列表；标记已读走 /notify/read（ID=0 全部已读）。
package notify

import (
	"strconv"

	notifydata "cnb.cool/liumou.site/GoPanel/internal/model/notify"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	notifysvc "cnb.cool/liumou.site/GoPanel/internal/service/notify"
)

// Handler 消息通知路由处理器。
type Handler struct {
	svc *notifysvc.Service
}

// New 创建处理器
func New() *Handler {
	return &Handler{svc: notifysvc.Svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`messages`, h.List)
	g.GET(`unread`, h.Unread)
	g.POST(`read`, h.MarkRead)
}

// List 消息列表（?since=<id> 增量拉取，?limit=<n> 限制条数）。
//
// @Summary 站内消息列表
// @Description 返回发布顺序倒序的消息列表与未读数（since 之后的消息；limit 缺省返回缓冲内全部）
// @Tags notify
// @Produce json
// @Param since query int false "只返回 ID 大于该值的消息"
// @Param limit query int false "条数上限（<=0 不限）"
// @Success 200 {object} response.Body "查询成功"
// @Router /notify/messages [get]
func (h *Handler) List(c *gin.Context) {
	since, _ := strconv.ParseInt(c.Query(`since`), 10, 64)
	limit, _ := strconv.Atoi(c.Query(`limit`))
	response.OK(c, h.svc.List(since, limit))
}

// Unread 未读消息数。
//
// @Summary 未读消息数
// @Description 供前端角标轮询
// @Tags notify
// @Produce json
// @Success 200 {object} response.Body "查询成功"
// @Router /notify/unread [get]
func (h *Handler) Unread(c *gin.Context) {
	response.OK(c, notifydata.UnreadResponse{Count: h.svc.UnreadCount()})
}

// MarkRead 标记已读（body.id=0 表示全部）。
//
// @Summary 标记消息已读
// @Description id=0 标记全部，否则标记单条；返回本次标记条数与剩余未读
// @Tags notify
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Router /notify/read [post]
func (h *Handler) MarkRead(c *gin.Context) {
	var req notifydata.ReadRequest
	// 解析失败（含空请求体）按「全部已读」处理：一键已读的简写形态
	_ = c.ShouldBindJSON(&req)
	response.OK(c, h.svc.MarkRead(req.ID))
}
