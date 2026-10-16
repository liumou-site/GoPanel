// forward.go 端口转发路由处理（参考 1Panel：仅 iptables / nftables，后端独立）。
package firewall

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/firewall"
)

// ForwardStatus 端口转发后端状态。
//
// @Summary 端口转发状态
// @Description 返回端口转发后端（iptables/nftables）、初始化状态与内核转发开关
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /firewall/forwards/status [get]
func (h *Handler) ForwardStatus(c *gin.Context) {
	st, err := firewall.ForwardSvc.Status()
	if err != nil {
		response.ServerError(c, forwardError(err))
		return
	}
	response.OK(c, firewalldata.ForwardStatusResult{Status: st})
}

// ForwardList 转发规则列表。
//
// @Summary 端口转发列表
// @Description 返回端口转发规则列表（协议/源端口/目标IP/目标端口/网卡/备注）
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /firewall/forwards [get]
func (h *Handler) ForwardList(c *gin.Context) {
	list, err := firewall.ForwardSvc.List(strings.TrimSpace(c.Query("backend")))
	if err != nil {
		response.ServerError(c, forwardError(err))
		return
	}
	response.OK(c, firewalldata.ForwardListResult{List: list, Total: len(list)})
}

// ForwardAdd 新增转发规则。
//
// @Summary 新增端口转发
// @Description 新增端口转发（目标为 127.0.0.1 表示本机，其他 IP 表示转发到其他服务器）
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.PortForwardOption true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /firewall/forwards [post]
func (h *Handler) ForwardAdd(c *gin.Context) {
	opt := &firewalldata.PortForwardOption{}
	if err := c.ShouldBindJSON(opt); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch err := firewall.ForwardSvc.Add(opt); {
	case err == nil:
		response.OK(c, nil)
	case errors.Is(err, firewall.ErrInvalidInput):
		response.BadRequest(c, forwardError(err))
	case errors.Is(err, firewall.ErrNotAvailable):
		response.BadRequest(c, forwardError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, forwardError(err))
	}
}

// ForwardDelete 删除转发规则。
//
// @Summary 删除端口转发
// @Description 删除一条端口转发及其配套规则
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.PortForward true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /firewall/forwards [delete]
func (h *Handler) ForwardDelete(c *gin.Context) {
	f := &firewalldata.PortForward{}
	if err := c.ShouldBindJSON(f); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch err := firewall.ForwardSvc.Remove(strings.TrimSpace(c.Query("backend")), f); {
	case err == nil:
		response.OK(c, nil)
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, forwardError(err))
	}
}

// ForwardBackends 可用转发后端列表。
//
// @Summary 转发后端列表
// @Description 返回 iptables / nftables 及当前环境是否已安装
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /firewall/forwards/backends [get]
func (h *Handler) ForwardBackends(c *gin.Context) {
	response.OK(c, firewalldata.ForwardBackendListResult{List: firewall.ForwardSvc.Backends()})
}

// forwardError 把转发相关错误翻译为友好中文提示。
func forwardError(err error) string {
	switch {
	case errors.Is(err, firewall.ErrNotAvailable):
		return `当前环境未检测到 iptables / nftables，无法使用端口转发`
	case errors.Is(err, firewall.ErrInvalidInput):
		return `参数不合法：协议需为 tcp/udp，源端口与目标端口为 1~65535，目标地址需为合法 IP`
	case isPermissionError(err):
		return `权限不足，无法修改端口转发规则：` + permissionHintText(err)
	}
	return `端口转发操作失败: ` + err.Error()
}
