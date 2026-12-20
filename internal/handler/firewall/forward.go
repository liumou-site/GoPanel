// forward.go 端口转发路由处理（socat 引擎）。
//
// 旧版这里还有 Forwards/Backends（iptables/nftables 后端列表）与
// 以原始规则文本为体的删除接口；socat 方案下规则按 uuid 寻址，
// 后端概念一并移除。
package firewall

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
	"cnb.cool/liuyi178/library/response"
)

// ForwardStatus 端口转发引擎状态。
//
// @Summary 端口转发状态
// @Description 返回 socat 可用性、systemd 恢复方式等引擎状态
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/forwards/status [get]
func (h *Handler) ForwardStatus(c *gin.Context) {
	st, err := firewall.ForwardSvc.Status()
	if err != nil {
		response.ServerError(c, forwardError(err))
		return
	}
	response.Success(c, "操作成功", firewalldata.ForwardStatusResult{Status: st})
}

// ForwardList 转发规则列表（分页）。
//
// @Summary 端口转发列表
// @Description 分页返回端口转发规则列表（协议/源端口/目标IP/目标端口/网卡/备注/运行状态/恢复方式）；port_status 为源端口监听状态（后台每 30 秒检测：listening/idle/conflict/unbound），port_occupant 为占用者描述
// @Tags firewall
// @Produce json
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 20；-1 表示不分页）"
// @Success 200 {object} response.Response{data=firewalldata.ForwardListResult} "操作成功"
// @Router /firewall/forwards [get]
func (h *Handler) ForwardList(c *gin.Context) {
	page := &firewalldata.ForwardPageQuery{
		Page: params.Int(c, "page", 0),
		Size: params.Int(c, "size", 0),
	}
	page.Normalize()
	list, total, err := firewall.ForwardSvc.List(page)
	if err != nil {
		response.ServerError(c, forwardError(err))
		return
	}
	response.Success(c, "操作成功", firewalldata.ForwardListResult{
		List:  list,
		Total: total,
		Page:  page.Page,
		Size:  page.Size,
	})
}

// ForwardAdd 新增转发规则（预检通过后落库并拉起 socat / systemd unit）。
//
// @Summary 新增端口转发
// @Description 新增端口转发（目标为 127.0.0.1 表示本机，其他 IP 表示转发到其他服务器）
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.PortForwardOption true "请求体"
// @Success 200 {object} response.Response "操作成功"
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
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrInvalidInput), errors.Is(err, firewall.ErrPortInUse):
		response.BadRequest(c, forwardError(err))
	case errors.Is(err, firewall.ErrSocatMissing):
		response.BadRequest(c, forwardError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, forwardError(err))
	}
}

// ForwardDelete 删除转发规则（停止运行态并删除存档）。
//
// @Summary 删除端口转发
// @Description 按规则 uuid 删除一条端口转发
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.ForwardDeleteInput true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/forwards [delete]
func (h *Handler) ForwardDelete(c *gin.Context) {
	in := &firewalldata.ForwardDeleteInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if strings.Compare(strings.TrimSpace(in.Uuid), ``) == 0 {
		response.BadRequest(c, "缺少规则 id")
		return
	}
	switch err := firewall.ForwardSvc.Remove(strings.TrimSpace(in.Uuid)); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrForwardNotFound):
		response.NotFound(c, forwardError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, forwardError(err))
	}
}

// ForwardOperate 启停一条转发规则（action=start/stop）。
//
// @Summary 启停端口转发
// @Description 启动或停止一条端口转发规则（停止保留存档、释放源端口）
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.ForwardOperateInput true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/forwards/operate [post]
func (h *Handler) ForwardOperate(c *gin.Context) {
	in := &firewalldata.ForwardOperateInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if strings.Compare(strings.TrimSpace(in.Uuid), ``) == 0 {
		response.BadRequest(c, "缺少规则 id")
		return
	}
	switch err := firewall.ForwardSvc.Operate(in.Uuid, in.Action); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrInvalidAction):
		response.BadRequest(c, forwardError(err))
	case errors.Is(err, firewall.ErrForwardNotFound):
		response.NotFound(c, forwardError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, forwardError(err))
	}
}

// forwardError 把转发相关错误翻译为友好中文提示。
func forwardError(err error) string {
	switch {
	case errors.Is(err, firewall.ErrSocatMissing):
		return `未检测到 socat，请先安装：Debian/Ubuntu 执行 apt install socat，RHEL/CentOS 执行 yum install socat`
	case errors.Is(err, firewall.ErrPortInUse):
		return `源端口被占用：` + err.Error()
	case errors.Is(err, firewall.ErrInvalidInput):
		return `参数不合法：协议需为 tcp/udp，源端口与目标端口为 1~65535，目标地址需为合法 IP`
	case errors.Is(err, firewall.ErrInvalidAction):
		return `启停动作只能为 start / stop`
	case errors.Is(err, firewall.ErrForwardNotFound):
		return `端口转发规则不存在或已删除`
	case isPermissionError(err):
		return `权限不足，无法修改端口转发：` + permissionHintText(err)
	}
	return `端口转发操作失败: ` + httperr.Reason(err)
}
