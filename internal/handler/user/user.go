// Package user 当前登录用户信息路由处理。
package user

import (
	"errors"
	"net/http"
	"strings"
	"time"

	userdata "cnb.cool/liumou178/GoPanel/internal/model/user"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	usersvc "cnb.cool/liumou178/GoPanel/internal/service/user"
	"cnb.cool/liuyi178/library/response"
)

// Handler 用户域路由处理器。
type Handler struct {
	svc *usersvc.Service // 用户业务服务（查询信息/校验并更新密码）
}

// New 创建用户域处理器。
func New(svc *usersvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录态）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/info`, h.Info)
	g.POST(`/password`, h.ChangePassword)
}

// Info 当前登录用户信息（前端 getCurrentUser 调用，新前端登录后首屏依赖）。
//
// @Summary 当前登录用户信息
// @Description 返回当前登录用户的基础信息（id、username、name、mobile 与 roles），供前端初始化用户状态；未登录返回 401
// @Tags user
// @Produce json
// @Success 200 {object} response.Response "查询成功"
// @Failure 401 {object} response.Response "未登录"
// @Failure 404 {object} response.Response "用户不存在"
// @Router /user/info [get]
func (h *Handler) Info(c *gin.Context) {
	uid := c.GetString(middleware.CtxUserID)
	if strings.Compare(uid, ``) == 0 {
		response.ErrorResponse(c, http.StatusUnauthorized, `未登录`)
		return
	}
	info, err := h.svc.Info(uid)
	if err != nil {
		response.NotFound(c, `用户不存在`)
		return
	}
	response.Success(c, "操作成功", *info)
}

// ChangePassword 修改当前登录用户密码。
// 流程：SM2 解密原/新密码 → 校验原密码 → 换盐落库新密码。
// 修改成功后递增用户认证版本，吊销该用户全部旧会话与令牌，需要重新登录。
//
// @Summary 修改当前用户密码
// @Description 校验原密码后更新为新密码；old_pass / new_pass 均为 SM2 加密密文（hex），与登录加密契约一致。新密码至少 8 位、包含字母/数字/符号中至少两类且不得与原密码相同
// @Tags user
// @Accept json
// @Produce json
// @Param body body userdata.PasswordChangeRequest true "原/新密码（SM2 密文）"
// @Success 200 {object} response.Response "修改成功"
// @Failure 400 {object} response.Response "参数错误或密码校验不通过"
// @Failure 401 {object} response.Response "未登录"
// @Router /user/password [post]
func (h *Handler) ChangePassword(c *gin.Context) {
	uid := c.GetString(middleware.CtxUserID)
	if strings.Compare(uid, ``) == 0 {
		response.ErrorResponse(c, http.StatusUnauthorized, `未登录`)
		return
	}
	var req userdata.PasswordChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	// 与登录一致的 SM2 解密（环境密钥绑定 UA，防跨端重放）
	oldPass, err := auth.SM2DecryptPassword(req.OldPass, c.GetHeader(`User-Agent`), time.Now())
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	newPass, err := auth.SM2DecryptPassword(req.NewPass, c.GetHeader(`User-Agent`), time.Now())
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	switch err := h.svc.ChangePassword(uid, oldPass, newPass); {
	case err == nil:
		response.Success(c, "操作成功", userdata.PasswordChangeResponse{Username: uid})
	case errors.Is(err, usersvc.ErrNotFound):
		response.NotFound(c, `用户不存在`)
	case errors.Is(err, usersvc.ErrInvalidPassword):
		response.BadRequest(c, `原密码错误`)
	case errors.Is(err, usersvc.ErrPasswordTooShort):
		response.BadRequest(c, `新密码至少 8 位，且需包含字母、数字、符号中的至少两类`)
	case errors.Is(err, usersvc.ErrPasswordSame):
		response.BadRequest(c, `新密码不能与原密码相同`)
	default:
		httperr.Failure(c, "密码更新失败，请稍后重试", err)
	}
}
