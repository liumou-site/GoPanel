// Package firewall 操作系统防火墙域 gin 路由处理。
//
// 迁移自 backend/handler/firewall.go：REST 风格，
// 语义与旧接口一一对应（状态/规则列表/新增/删除/启停/可用实现）。
package firewall

import (
	"errors"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// Handler 防火墙域路由处理器。
type Handler struct {
	svc *firewall.FirewallService // 防火墙业务服务（规则增删改查/启停）
}

// New 创建防火墙处理器。
func New(svc *firewall.FirewallService) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`status`, h.Status)
	g.GET(`rules`, h.Rules)
	g.GET(`rules/check`, h.RuleCheck)
	g.POST(`rules`, h.RuleAdd)
	g.DELETE(`rules`, h.RuleDelete)
	g.POST(`toggle`, h.Toggle)
	g.GET(`backends`, h.Backends)
	// 端口转发（socat 引擎：每条规则一个进程 / unit）
	g.GET(`forwards/status`, h.ForwardStatus)
	g.GET(`forwards`, h.ForwardList)
	g.POST(`forwards`, h.ForwardAdd)
	g.DELETE(`forwards`, h.ForwardDelete)
	g.POST(`forwards/operate`, h.ForwardOperate)
}

// Status 防火墙状态与执行环境。
//
// @Summary 防火墙状态
// @Description 返回当前防火墙实现（firewalld/ufw/nftables/iptables）与开启状态、是否支持规则管理
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/status [get]
func (h *Handler) Status(c *gin.Context) {
	status, env, err := h.svc.Status()
	if err != nil {
		response.ServerError(c, firewallError(err))
		return
	}
	perm, permErr := h.svc.Permission()
	if permErr != nil {
		response.ServerError(c, firewallError(permErr))
		return
	}
	response.Success(c, "操作成功", firewalldata.StatusResult{Status: status, Environment: env, Permission: perm})
}

// Rules 规则列表（分页）。
//
// @Summary 防火墙规则列表
// @Description 分页返回当前防火墙实现下的规则列表（含来源/目标地址、端口、协议、动作与备注）；exclude_docker=true 时默认不返回 Docker 自动规则并给出被过滤条数
// @Tags firewall
// @Produce json
// @Param backend query string false "防火墙实现（空=自动探测）"
// @Param direction query string false "方向 in/out"
// @Param action query string false "动作 allow/deny/reject"
// @Param protocol query string false "协议 tcp/udp"
// @Param port query string false "端口（单端口/列表/范围均可命中）"
// @Param source query string false "来源地址（IP 或 CIDR 片段）"
// @Param keyword query string false "关键字（端口/IP/表链/备注/原始文本）"
// @Param exclude_docker query bool false "是否剔除 Docker 自动规则（默认 false）"
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 20；-1 表示不分页）"
// @Success 200 {object} response.Response{data=firewalldata.RuleListResult} "操作成功"
// @Router /firewall/rules [get]
func (h *Handler) Rules(c *gin.Context) {
	page := &firewalldata.RulePageQuery{
		Page:          params.Int(c, "page", 0),
		Size:          params.Int(c, "size", 0),
		ExcludeDocker: boolQuery(c, "exclude_docker"),
	}
	page.Normalize()
	result, err := h.svc.ListRulesPage(strings.TrimSpace(c.Query("backend")), ruleQuery(c), page)
	if err != nil {
		response.ServerError(c, firewallError(err))
		return
	}
	response.Success(c, "操作成功", firewalldata.RuleListResult{
		List:           result.List,
		Total:          result.Total,
		Page:           page.Page,
		Size:           page.Size,
		DockerFiltered: result.DockerFiltered,
	})
}

// boolQuery 解析布尔查询参数（true/1 均为真，其余为假）。
func boolQuery(c *gin.Context, name string) bool {
	switch strings.ToLower(strings.TrimSpace(c.Query(name))) {
	case `true`, `1`, `yes`, `on`:
		return true
	}
	return false
}

// ruleQuery 解析规则列表 / 体检共用的查询条件
func ruleQuery(c *gin.Context) *firewall.RuleQuery {
	return &firewall.RuleQuery{
		Direction: strings.TrimSpace(c.Query("direction")),
		Action:    strings.TrimSpace(c.Query("action")),
		Protocol:  strings.TrimSpace(c.Query("protocol")),
		Port:      strings.TrimSpace(c.Query("port")),
		Source:    strings.TrimSpace(c.Query("source")),
		Keyword:   strings.TrimSpace(c.Query("keyword")),
	}
}

// RuleCheck 规则体检（只读）。
//
// @Summary 检查防火墙规则
// @Description 只读检查现有规则列表：重复规则、放行任意来源、被前面规则覆盖而永不生效的规则
// @Tags firewall
// @Produce json
// @Param direction query string false "方向 in/out"
// @Param action query string false "动作 allow/deny/reject"
// @Param protocol query string false "协议 tcp/udp"
// @Param port query string false "端口（单端口/列表/范围均可命中）"
// @Param source query string false "来源地址（IP 或 CIDR 片段）"
// @Param keyword query string false "关键字（端口/IP/表链/备注/原始文本）"
// @Success 200 {object} response.Response{data=firewalldata.RuleCheckResult} "操作成功"
// @Router /firewall/rules/check [get]
func (h *Handler) RuleCheck(c *gin.Context) {
	result, err := h.svc.CheckRules(strings.TrimSpace(c.Query("backend")), ruleQuery(c))
	if err != nil {
		response.ServerError(c, firewallError(err))
		return
	}
	response.Success(c, "操作成功", result)
}

// RuleAdd 新增规则（action=allow/deny/reject）。
//
// @Summary 新增防火墙规则
// @Description 新增一条防火墙规则（放行/拒绝指定来源与端口）；permanent 缺省 true，传 false 表示仅本次运行、重启后失效
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.Rule true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/rules [post]
func (h *Handler) RuleAdd(c *gin.Context) {
	opt := &firewall.CreateRuleOption{}
	if err := c.ShouldBindJSON(opt); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	opt.Port = strings.TrimSpace(opt.Port)
	opt.Source = strings.TrimSpace(opt.Source)
	opt.Dest = strings.TrimSpace(opt.Dest)
	opt.Zone = strings.TrimSpace(opt.Zone)
	opt.Remark = strings.TrimSpace(opt.Remark)
	// permanent 不在这里写死：缺省（未传）由 service 按「默认持久化」处理，
	// 只有用户显式关掉开关时才传 false
	switch err := h.svc.AddRule(strings.TrimSpace(c.Query("backend")), opt); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrInvalidInput):
		response.BadRequest(c, firewallError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, firewallError(err))
	}
}

// RuleDelete 按规则标识删除规则。
//
// @Summary 删除防火墙规则
// @Description 按规则标识删除防火墙规则
// @Tags firewall
// @Accept json
// @Produce json
// @Param body body firewalldata.Rule true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/rules [delete]
func (h *Handler) RuleDelete(c *gin.Context) {
	form := firewalldata.Rule{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch err := h.svc.RemoveRule(strings.TrimSpace(c.Query("backend")), &form); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrInvalidRuleID):
		response.BadRequest(c, firewallError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, firewallError(err))
	}
}

// Toggle 启停防火墙。
//
// @Summary 开关防火墙
// @Description 开启或关闭防火墙服务
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/toggle [post]
func (h *Handler) Toggle(c *gin.Context) {
	action := strings.TrimSpace(c.Query("action"))
	if strings.Compare(action, ``) == 0 {
		response.BadRequest(c, "action 参数不能为空")
		return
	}
	switch err := h.svc.Toggle(strings.TrimSpace(c.Query("backend")), action); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, firewall.ErrUnsupported):
		response.BadRequest(c, firewallError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, firewallError(err))
	}
}

// Backends 可用防火墙实现列表。
//
// @Summary 可用防火墙实现
// @Description 返回系统上可用的防火墙实现列表与当前生效实现
// @Tags firewall
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /firewall/backends [get]
func (h *Handler) Backends(c *gin.Context) {
	response.Success(c, "操作成功", firewalldata.BackendListResult{List: firewall.FirewallBackends()})
}
