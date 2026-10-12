// Package notify 站内消息通知域 gin 路由处理。
//
// 前端轮询模型：页面挂载后定时拉 /notify/unread 显示角标；顶栏铃铛抽屉
// 只拉未读（read=unread，限 5 条），历史消息统一在通知中心页纳管
// （/notify/messages 分页筛选、/notify/read 标记已读、/notify/:id 删除）。
package notify

import (
	"errors"
	"strconv"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	notifydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/notify"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	notifysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/notify"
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
	g.DELETE(`:id`, h.Delete)
}

// List 消息列表。
//
// 通知中心分页：?page=&size=&level=&read=（read 取 unread / read，空为全部）；
// 兼容铃铛增量拉取：?since=<id>&limit=<n>（不带 page 参数时）。
//
// @Summary 站内消息列表
// @Description 分页筛选（通知中心）或按 since 增量拉取；返回倒序列表、未读总数与筛选总数
// @Tags notify
// @Produce json
// @Param page query int false "页码（传入该参数即走通知中心分页模式）"
// @Param size query int false "每页条数（默认 20，最大 100）"
// @Param level query string false "级别筛选 info / warn / error"
// @Param read query string false "已读筛选 unread / read（空为全部）"
// @Param since query int false "增量模式：只返回 ID 大于该值的消息"
// @Param limit query int false "增量模式：条数上限（<=0 不限）"
// @Success 200 {object} response.Body "查询成功"
// @Failure 500 {object} response.Body "查询失败"
// @Router /notify/messages [get]
func (h *Handler) List(c *gin.Context) {
	if _, paged := c.GetQuery(`page`); paged {
		query := &notifydata.QueryRequest{
			Level: c.Query(`level`),
			Read:  c.Query(`read`),
		}
		query.Page, _ = strconv.Atoi(c.Query(`page`))
		query.Size, _ = strconv.Atoi(c.Query(`size`))
		res, err := h.svc.Page(query)
		if err != nil {
			response.ServerError(c, err.Error())
			return
		}
		response.OK(c, res)
		return
	}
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
// @Failure 500 {object} response.Body "操作失败"
// @Router /notify/read [post]
func (h *Handler) MarkRead(c *gin.Context) {
	var req notifydata.ReadRequest
	// 解析失败（含空请求体）按「全部已读」处理：一键已读的简写形态
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.MarkRead(req.ID)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.OK(c, res)
}

// Delete 删除单条消息。
//
// @Summary 删除站内消息
// @Description 通知中心删除单条历史消息
// @Tags notify
// @Produce json
// @Param id path int true "消息 ID"
// @Success 200 {object} response.Body "删除成功"
// @Failure 400 {object} response.Body "参数错误"
// @Failure 404 {object} response.Body "消息不存在"
// @Failure 500 {object} response.Body "删除失败"
// @Router /notify/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param(`id`), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, `消息 ID 无效`)
		return
	}
	res, derr := h.svc.Delete(id)
	if derr != nil {
		if errors.Is(derr, berrors.ErrNotFound) {
			response.NotFound(c, `消息不存在`)
			return
		}
		response.ServerError(c, derr.Error())
		return
	}
	response.OK(c, res)
}
