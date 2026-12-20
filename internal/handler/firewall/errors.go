// errors.go 防火墙域的错误翻译与 HTTP 状态码映射。
//
// 权限不足（缺 root / CAP_NET_ADMIN）不是「服务器故障」，统一回 403 并带上
// 「缺什么、怎么补」，避免前端把它当未知错误吞掉 —— 用户需要的是可操作结论。
package firewall

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
	"cnb.cool/liuyi178/library/response"
)

// isPermissionError 是否为权限不足类错误（缺 root / CAP_NET_ADMIN）。
func isPermissionError(err error) bool {
	return errors.Is(err, firewall.ErrPermission) || errors.Is(err, firewall.ErrReadOnly)
}

// forbidden 权限不足：返回 403，并说明缺什么、怎么补。
// 这类错误不是「服务器故障」，用 400 会让前端按未知错误处理。
func forbidden(c *gin.Context, err error) {
	response.ErrorResponse(c, http.StatusForbidden, firewallError(err))
}

// firewallError 把 service 层错误翻译为友好的中文提示。
func firewallError(err error) string {
	switch {
	case errors.Is(err, firewall.ErrNotAvailable):
		return `当前环境未检测到可用的防火墙（firewalld / ufw / nftables / iptables）`
	case errors.Is(err, firewall.ErrUnsupported):
		return `当前防火墙实现不支持该操作`
	case errors.Is(err, firewall.ErrReadOnly):
		return `权限不足，只能查看防火墙规则，无法修改：` + permissionHintText(err)
	case errors.Is(err, firewall.ErrPermission):
		return `权限不足，无法执行防火墙命令：` + permissionHintText(err)
	case errors.Is(err, firewall.ErrInvalidInput):
		return `参数不合法：动作需为 allow/deny/reject，端口与地址至少填写一项且格式正确`
	case errors.Is(err, firewall.ErrInvalidRuleID):
		return `规则标识缺失，无法定位要删除的规则`
	case errors.Is(err, firewall.ErrPersistFailed):
		// 规则本身已经下发成功，只是没写进持久化配置：不要加「操作失败」前缀，
		// 否则用户会以为规则没生效而重复添加
		return httperr.Reason(err)
	}
	// 命令层错误（含 stderr）直接透出，便于用户定位权限等问题
	return `防火墙操作失败: ` + httperr.Reason(err)
}

// permissionHintText 从包装错误里取出「缺什么」的说明（没有则给通用提示）。
func permissionHintText(err error) string {
	msg := err.Error()
	if idx := strings.Index(msg, `: `); idx >= 0 && idx+2 < len(msg) {
		return msg[idx+2:]
	}
	return `需要 root（或以非 root 运行并授予 CAP_NET_ADMIN 能力）`
}
