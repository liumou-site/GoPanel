// 堡垒机安全码：状态 / 校验 / 设置 / 开关。
package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// Security 安全码防护状态。
//
// @Summary 安全码状态
// @Description 返回堡垒机安全码防护开关与本次会话免校验剩余时间
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/security [get]
func (h *Handler) Security(c *gin.Context) {
	enabled := bastion.BastionSecurityEnabled()
	hasCode := bastion.BastionHasSecurityCode()
	token := gateSession(c)
	verified := enabled && !bastion.BastionGateRequired(token)
	response.Success(c, "操作成功", bastiondata.SecurityStatusResult{
		Enabled:  enabled,
		HasCode:  hasCode,
		Verified: verified,
		Required: enabled && !verified,
	})
}

// SecurityVerify 校验安全码（通过后本次会话 30 分钟可执行连接类操作）。
//
// @Summary 校验安全码
// @Description 校验安全码，通过后本次会话 30 分钟内免重复输入
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/security/verify [post]
func (h *Handler) SecurityVerify(c *gin.Context) {
	var req struct {
		Code string `json:"code"` // 待校验的安全码
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if !bastion.BastionHasSecurityCode() {
		response.BadRequest(c, bastionError(bastion.ErrSecurityCodeNotSet))
		return
	}
	if !bastion.BastionCheckSecurityCode(req.Code) {
		response.ErrorResponse(c, 403, bastionError(bastion.ErrSecurityCodeWrong))
		return
	}
	bastion.BastionMarkGatePassed(gateSession(c))
	response.Success(c, "操作成功", bastiondata.SecurityVerifiedResult{Verified: true})
}

// SecuritySet 首次设置或重置安全码。
//
// @Summary 设置安全码
// @Description 设置或修改安全码（需先通过校验；仅保存加盐摘要，无法找回）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/security/set [post]
func (h *Handler) SecuritySet(c *gin.Context) {
	var req struct {
		Code    string `json:"code"`     // 新安全码
		OldCode string `json:"old_code"` // 旧安全码（已启用时修改需校验）
		Enabled *bool  `json:"enabled"`  // 目标开关状态
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if bastion.BastionHasSecurityCode() && !bastion.BastionCheckSecurityCode(req.OldCode) {
		response.ErrorResponse(c, 403, bastionError(bastion.ErrSecurityCodeWrong))
		return
	}
	view, err := bastion.BastionSetSecurityCode(req.Code, enabled)
	if err != nil {
		if strings.Contains(err.Error(), `长度`) {
			response.BadRequest(c, "安全码长度需为 4-64 位")
			return
		}
		httperr.Failure(c, "设置安全码失败", err)
		return
	}
	// 设置成功即视为本次会话已通过校验，避免立刻再次输入
	bastion.BastionMarkGatePassed(gateSession(c))
	response.Success(c, "操作成功", view)
}

// SecurityToggle 开启或关闭安全码防护。
//
// @Summary 开关安全码防护
// @Description 开启或关闭安全码防护（关闭同样需要校验）
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/security/toggle [post]
func (h *Handler) SecurityToggle(c *gin.Context) {
	var req struct {
		Enabled *bool  `json:"enabled"` // 目标开关状态
		Code    string `json:"code"`    // 安全码（关闭防护时校验用）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	enabled := false
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if !enabled {
		if !bastion.BastionHasSecurityCode() {
			response.BadRequest(c, bastionError(bastion.ErrSecurityCodeNotSet))
			return
		}
		if !bastion.BastionCheckSecurityCode(req.Code) {
			response.ErrorResponse(c, 403, bastionError(bastion.ErrSecurityCodeWrong))
			return
		}
	}
	view, err := bastion.BastionSetSecurityEnabled(enabled)
	if err != nil {
		if strings.Contains(err.Error(), `尚未设置`) {
			response.BadRequest(c, bastionError(err))
			return
		}
		httperr.Failure(c, "更新安全码开关失败", err)
		return
	}
	response.Success(c, "操作成功", view)
}
