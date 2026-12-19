// 堡垒机表单连通性检测 / 连接票据 / WebSocket SSH 终端。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// HostCheckInput 表单连通性检测（保存前实测，不落库、不回写状态）。
//
// @Summary 堡垒机主机表单连通性检测
// @Description 使用表单当前填写的信息实际拨号 SSH 检测连通性；编辑模式凭据留空时回退使用已托管凭据（需安全码门禁）
// @Tags bastion
// @Produce json
// @Param body body bastiondata.FormCheckRequest true "表单数据"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts/check [post]
func (h *Handler) HostCheckInput(c *gin.Context) {
	req := &bastiondata.FormCheckRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	// 回退使用托管凭据（编辑模式留空凭据）属于凭据类操作，需通过安全码门禁
	if strings.Compare(req.Uuid, ``) != 0 && !req.HasCredential() && !h.requireGate(c) {
		return
	}
	result, err := bastion.BastionHostCheckInput(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", result)
	case errors.Is(err, bastion.ErrNotFound):
		response.NotFound(c, bastionError(err))
	case errors.Is(err, bastion.ErrInvalidInput),
		errors.Is(err, bastion.ErrCredentialMissing):
		response.BadRequest(c, bastionError(err))
	default:
		response.ErrorResponse(c, 502, "检测主机失败: "+bastionError(err))
	}
}

// HostConnect 签发一次性连接票据（需通过安全码门禁）。
//
// 主机未托管凭据时，请求体需携带本次连接临时输入的密码 / 私钥（不落库）。
//
// @Summary 签发堡垒机连接票据
// @Description 校验主机可连接后签发一次性 WebSocket 终端票据（60 秒有效）
// @Tags bastion
// @Produce json
// @Param id path int true "主机ID"
// @Param body body bastiondata.ConnectRequest false "临时凭据（主机未托管凭据时必填）"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/hosts/{id}/connect [post]
func (h *Handler) HostConnect(c *gin.Context) {
	if !h.requireGate(c) {
		return
	}
	req := &bastiondata.ConnectRequest{}
	// 兼容无请求体的调用（已托管凭据的主机）
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(req); err != nil {
			_ = c.Error(err)
			response.BadRequest(c, "参数错误")
			return
		}
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := bastion.BastionHostConnectTicket(uuid, req, bastion.ConnectMeta{
		Username: c.GetString(middleware.CtxUserID),
		ClientIP: c.ClientIP(),
	})
	switch {
	case err == nil:
		response.Success(c, "操作成功", view)
	case errors.Is(err, bastion.ErrDisabled):
		response.ErrorResponse(c, 403, err.Error())
	case errors.Is(err, bastion.ErrNotFound):
		response.NotFound(c, bastionError(err))
	case errors.Is(err, bastion.ErrCredentialMissing),
		errors.Is(err, bastion.ErrInvalidInput):
		response.BadRequest(c, bastionError(err))
	default:
		response.ServerError(c, "签发连接票据失败: "+bastionError(err))
	}
}

// Terminal WebSocket SSH 终端（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 堡垒机 WebSocket 终端
// @Description 通过一次性票据建立 WebSocket 通道并桥接目标主机 SSH Shell
// @Tags bastion
// @Param ticket query string true "一次性连接票据"
// @Param cols query int false "终端列数（默认 80）"
// @Param rows query int false "终端行数（默认 24）"
// @Success 101 {string} string "切换为 WebSocket"
// @Router /bastion/terminal [get]
func (h *Handler) Terminal(c *gin.Context) {
	if err := bastion.ServeSSHTerminal(c.Writer, c.Request); err != nil {
		// WebSocket 已升级时无法再写响应
		if c.Writer.Written() {
			return
		}
		switch {
		case errors.Is(err, bastion.ErrDisabled),
			errors.Is(err, bastion.ErrTicketInvalid),
			errors.Is(err, bastion.ErrTicketExpired),
			errors.Is(err, bastion.ErrSecurityCodeRequired):
			response.ErrorResponse(c, 403, err.Error())
		case errors.Is(err, bastion.ErrNotFound):
			response.NotFound(c, bastionError(err))
		case errors.Is(err, bastion.ErrCredentialMissing):
			response.BadRequest(c, bastionError(err))
		default:
			response.ErrorResponse(c, 502, "建立终端连接失败: "+bastionError(err))
		}
	}
}

// RegisterPublic 注册免登录路由（WebSocket 终端与会话旁观，均以一次性票据鉴权）。
// 同样经过 featureGuard：功能关闭后旧票据也不能再建立 WebSocket 连接。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	guarded := g.Group(``, featureGuard())
	guarded.GET(`terminal`, h.Terminal)
	guarded.GET(`session-monitor`, h.SessionMonitor)
}
