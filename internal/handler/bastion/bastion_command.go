// bastion_command.go 敏感命令规则与命令审计路由。
//
// 产品口径：**审计为主、拦截为辅**。规则命中即拦（尽力而为），
// 但所有命令行（含未命中的）都落一条审计流水，供事后追溯。
package bastion

import (
	"errors"
	"strconv"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// registerCommandRoutes 注册命令管控路由（由 Register 调用）。
func (h *Handler) registerCommandRoutes(g *gin.RouterGroup) {
	g.GET(`command-rules`, h.CommandRuleIndex)
	g.POST(`command-rules`, h.CommandRuleSave)
	g.PUT(`command-rules/:id`, h.CommandRuleSave)
	g.DELETE(`command-rules/:id`, h.CommandRuleDelete)
	g.POST(`command-rules/:id/toggle`, h.CommandRuleToggle)
	g.GET(`command-audits`, h.CommandAuditIndex)
	g.GET(`sessions/:id/commands`, h.SessionCommands)
}

// CommandRuleIndex 敏感命令规则列表。
//
// @Summary 敏感命令规则列表
// @Description 返回全部敏感命令规则（含系统预置项与启用状态）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/command-rules [get]
func (h *Handler) CommandRuleIndex(c *gin.Context) {
	rows, err := bastion.CommandRuleList()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询命令规则失败", err)
		return
	}
	response.Success(c, "操作成功", bastiondata.CommandRuleListResult{List: rows})
}

// CommandRuleSave 新增或修改命令规则。
//
// @Summary 保存敏感命令规则
// @Description Id 为 0 时新增，否则修改；正则规则保存前校验可编译
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/command-rules [post]
func (h *Handler) CommandRuleSave(c *gin.Context) {
	in := &bastiondata.CommandRule{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	if id := strings.TrimSpace(c.Param(`id`)); strings.Compare(id, ``) != 0 {
		if v, err := strconv.Atoi(id); err == nil && v > 0 {
			in.Id = uint(v)
		}
	}
	view, err := bastion.CommandRuleSave(in)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// CommandRuleDelete 删除命令规则（预置项拒绝）。
//
// @Summary 删除敏感命令规则
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/command-rules/{id} [delete]
func (h *Handler) CommandRuleDelete(c *gin.Context) {
	err := bastion.CommandRuleDelete(uint(atoi(c, `id`)))
	switch {
	case err == nil:
		response.Success(c, "操作成功", bastiondata.CommandRuleDeleteResult{Deleted: true})
	case errors.Is(err, bastion.ErrRuleNotFound), errors.Is(err, bastion.ErrBuiltinRuleReadonly):
		response.BadRequest(c, err.Error())
	default:
		_ = c.Error(err)
		httperr.Failure(c, "删除命令规则失败", err)
	}
}

// CommandRuleToggle 启用或禁用命令规则。
//
// @Summary 启停敏感命令规则
// @Description 请求体 {enable: bool}；变更对下一次建立的会话生效
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/command-rules/{id}/toggle [post]
func (h *Handler) CommandRuleToggle(c *gin.Context) {
	var body struct {
		Enable *bool `json:"enable"` // 是否启用
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Enable == nil {
		response.BadRequest(c, `参数错误：缺少 enable`)
		return
	}
	err := bastion.CommandRuleToggle(uint(atoi(c, `id`)), *body.Enable)
	switch {
	case err == nil:
		response.Success(c, "操作成功", bastiondata.CommandRuleToggleResult{Enable: *body.Enable})
	case errors.Is(err, bastion.ErrRuleNotFound):
		response.BadRequest(c, err.Error())
	default:
		_ = c.Error(err)
		httperr.Failure(c, "更新命令规则失败", err)
	}
}

// CommandAuditIndex 命令审计流水（历史命令记录）。
//
// @Summary 历史命令审计
// @Description 分页查询会话命令流水（含拦截记录），支持操作者/主机/会话/关键字/时间区间过滤
// @Tags bastion
// @Produce json
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /bastion/command-audits [get]
func (h *Handler) CommandAuditIndex(c *gin.Context) {
	q := &bastiondata.CommandQuery{
		SessionId: strings.TrimSpace(c.Query(`session_id`)),
		Username:  strings.TrimSpace(c.Query(`username`)),
		HostUuid:  strings.TrimSpace(c.Query(`host_uuid`)),
		Keyword:   strings.TrimSpace(c.Query(`keyword`)),
		From:      uint(atoi(c, `from`)),
		To:        uint(atoi(c, `to`)),
		Page:      atoi(c, `page`),
		Size:      atoi(c, `size`),
	}
	if v := strings.TrimSpace(c.Query(`blocked`)); strings.EqualFold(v, `true`) || strings.EqualFold(v, `false`) {
		blocked := strings.EqualFold(v, `true`)
		q.Blocked = &blocked
	}
	rows, total, err := bastion.CommandHitList(q)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询命令审计失败", err)
		return
	}
	q.Normalize()
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: q.Page, PageSize: q.Size}))
}

// SessionCommands 某次会话的命令流水（会话详情回看）。
//
// @Summary 会话命令流水
// @Description 返回指定会话内的全部命令记录（按时间正序，含拦截标记）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/sessions/{id}/commands [get]
func (h *Handler) SessionCommands(c *gin.Context) {
	rows, err := bastion.CommandHitBySession(c.Param(`id`))
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `会话号不合法`)
		return
	}
	response.Success(c, "操作成功", bastiondata.SessionCommandListResult{List: rows})
}
