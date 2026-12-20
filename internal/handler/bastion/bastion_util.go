// bastion_helper.go：路由/参数解析与错误翻译等内部工具函数。
// 从 bastion.go 拆出以满足 checkline 单文件行数上限。
package bastion

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// atoi 解析查询参数为 int（非法输入回退 0）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}

// gateSession 提取当前会话标识（用于安全码门禁的会话级校验）。
func gateSession(c *gin.Context) string {
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.Compare(auth, ``) != 0 {
		lower := strings.ToLower(auth)
		if strings.HasPrefix(lower, `bearer `) {
			return strings.TrimSpace(auth[len(`bearer `):])
		}
		return auth
	}
	for _, cookie := range c.Request.Cookies() {
		if strings.Compare(cookie.Name, `gopanel-admin-token`) == 0 {
			return strings.TrimSpace(cookie.Value)
		}
	}
	return ``
}

// requireGate 断言当前会话已通过安全码校验；未通过时写入 403 并中断。
func (h *Handler) requireGate(c *gin.Context) bool {
	if err := bastion.RequireGate(gateSession(c)); err != nil {
		response.ErrorResponse(c, 403, bastionError(err))
		return false
	}
	return true
}

// bastionError 把 service 层错误翻译为统一提示。
func bastionError(err error) string {
	switch {
	case errors.Is(err, bastion.ErrNotFound):
		return `目标主机不存在，请刷新后重试`
	case errors.Is(err, bastion.ErrGroupNotFound):
		return `目标分组不存在，请刷新后重试`
	case errors.Is(err, bastion.ErrConflict):
		return `主机名称已存在`
	case errors.Is(err, bastion.ErrGroupConflict):
		return `分组名称已存在`
	case errors.Is(err, bastion.ErrInvalidInput):
		return `参数不合法（名称、地址、端口、用户名与认证方式是否填写正确？）`
	case errors.Is(err, bastion.ErrCredentialMissing):
		return `缺少登录凭据（密码认证需填写密码，私钥认证需填写私钥）`
	case errors.Is(err, bastion.ErrSecurityCodeRequired):
		return `需要校验安全码后才能操作`
	case errors.Is(err, bastion.ErrSecurityCodeWrong):
		return `安全码不正确`
	case errors.Is(err, bastion.ErrSecurityCodeNotSet):
		return `尚未设置安全码，请先设置安全码`
	case errors.Is(err, bastion.ErrSessionNotFound):
		return `会话记录不存在，请刷新后重试`
	case errors.Is(err, bastion.ErrSessionOffline):
		return `会话已结束或不在线`
	case errors.Is(err, bastion.ErrReplayNotFound):
		return `该会话没有录制文件`
	}
	return httperr.Reason(err)
}
