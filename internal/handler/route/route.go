// Package route 系统路由管理域 gin 路由处理。
//
// REST 风格（挂 /route，需登录）：
//   - GET    /route/status      环境与权限状态（含网卡清单）
//   - GET    /route/list        路由表（可按 family / table 过滤）
//   - GET    /route/policies    策略路由
//   - GET    /route/devices     网卡清单
//   - POST   /route/rules       新增静态路由
//   - DELETE /route/rules       删除静态路由
//   - POST   /route/policies    新增策略路由
//   - DELETE /route/policies    删除策略路由
package route

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	routesvc "cnb.cool/liumou178/GoPanel/internal/service/route"
	"cnb.cool/liuyi178/library/response"
)

// Handler 路由管理域路由处理器。
type Handler struct {
	svc *routesvc.Service // 路由业务服务
}

// New 创建路由管理处理器。
func New(svc *routesvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/status`, h.Status)
	g.GET(`/list`, h.List)
	g.GET(`/devices`, h.Devices)
	g.GET(`/policies`, h.PolicyList)
	g.POST(`/rules`, h.Add)
	g.DELETE(`/rules`, h.Remove)
	g.POST(`/policies`, h.AddPolicy)
	g.DELETE(`/policies`, h.RemovePolicy)
}

// Status 路由管理状态。
//
// @Summary 路由管理状态
// @Description 返回 iproute2 可用性、读写权限、内核转发与反向路径过滤开关、网卡清单
// @Tags route
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /route/status [get]
func (h *Handler) Status(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.Status())
}

// List 路由表。
//
// @Summary 路由表
// @Description 返回内核路由表（IPv4 / IPv6、全部表），含默认路由、直连路由与静态路由；可按地址族与表过滤
// @Tags route
// @Produce json
// @Param family query string false "地址族 ipv4/ipv6，留空为全部"
// @Param table query string false "路由表 main/local/自定义表名或表号，留空为全部"
// @Success 200 {object} response.Response "操作成功"
// @Router /route/list [get]
func (h *Handler) List(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.List(c.Query(`family`), c.Query(`table`)))
}

// Devices 网卡清单。
//
// @Summary 网卡清单
// @Description 返回网卡名、UP 状态、已配置地址与是否为默认出口
// @Tags route
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /route/devices [get]
func (h *Handler) Devices(c *gin.Context) {
	response.Success(c, "操作成功", routedata.DeviceListResult{List: h.svc.Devices()})
}

// PolicyList 策略路由列表。
//
// @Summary 策略路由列表
// @Description 返回 ip rule 策略路由（优先级、源/目标条件、标记与查表）；内核自动生成的前缀抑制规则不展示
// @Tags route
// @Produce json
// @Param family query string false "地址族 ipv4/ipv6，留空为全部"
// @Success 200 {object} response.Response "操作成功"
// @Router /route/policies [get]
func (h *Handler) PolicyList(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.Policies(c.Query(`family`)))
}

// Add 新增静态路由。
//
// @Summary 新增静态路由
// @Description 向主路由表或自定义表添加一条静态路由；persist=true 时同时写入系统配置（重启后保留）
// @Tags route
// @Accept json
// @Produce json
// @Param body body routedata.CreateRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Failure 403 {object} response.Response "权限不足"
// @Router /route/rules [post]
func (h *Handler) Add(c *gin.Context) {
	req := &routedata.CreateRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	switch err := h.svc.Add(req); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case routesvc.IsInvalidInput(err):
		response.BadRequest(c, routeError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, routeError(err))
	}
}

// Remove 删除静态路由。
//
// @Summary 删除静态路由
// @Description 删除一条静态路由；同目标多条路由时用网关 / 出口网卡精确匹配；persist=true 时同步清理系统配置
// @Tags route
// @Accept json
// @Produce json
// @Param body body routedata.DeleteRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Failure 403 {object} response.Response "权限不足"
// @Router /route/rules [delete]
func (h *Handler) Remove(c *gin.Context) {
	req := &routedata.DeleteRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	switch err := h.svc.Remove(req); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case routesvc.IsInvalidInput(err):
		response.BadRequest(c, routeError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, routeError(err))
	}
}

// AddPolicy 新增策略路由。
//
// @Summary 新增策略路由
// @Description 新增一条 ip rule（按源/目标地址或防火墙标记选择路由表）；priority=0 时自动取一个空档
// @Tags route
// @Accept json
// @Produce json
// @Param body body routedata.PolicyCreateRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Failure 403 {object} response.Response "权限不足"
// @Router /route/policies [post]
func (h *Handler) AddPolicy(c *gin.Context) {
	req := &routedata.PolicyCreateRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	switch err := h.svc.AddPolicy(req); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case routesvc.IsInvalidInput(err):
		response.BadRequest(c, routeError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, routeError(err))
	}
}

// RemovePolicy 删除策略路由。
//
// @Summary 删除策略路由
// @Description 按优先级与条件删除一条 ip rule
// @Tags route
// @Accept json
// @Produce json
// @Param body body routedata.PolicyDeleteRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Failure 403 {object} response.Response "权限不足"
// @Router /route/policies [delete]
func (h *Handler) RemovePolicy(c *gin.Context) {
	req := &routedata.PolicyDeleteRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	switch err := h.svc.RemovePolicy(req); {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case routesvc.IsInvalidInput(err):
		response.BadRequest(c, routeError(err))
	case isPermissionError(err):
		forbidden(c, err)
	default:
		response.ServerError(c, routeError(err))
	}
}

// isPermissionError 是否为权限不足类错误。
func isPermissionError(err error) bool {
	return errors.Is(err, routesvc.ErrPermission) || errors.Is(err, routesvc.ErrReadOnly)
}

// forbidden 权限不足：返回 403 并说明缺什么、怎么补。
func forbidden(c *gin.Context, err error) {
	response.ErrorResponse(c, 403, routeError(err))
}

// routeError 把服务层错误翻译为友好的中文提示。
func routeError(err error) string {
	switch {
	case errors.Is(err, routesvc.ErrNotAvailable):
		return `当前环境未检测到 ip 命令（iproute2），无法管理路由`
	case routesvc.IsInvalidInput(err):
		return strings.TrimPrefix(err.Error(), routesvc.ErrInvalidInput.Error()+`: `)
	case isPermissionError(err):
		return `权限不足，无法修改系统路由：` + permissionHintText(err)
	}
	// 内核原始报错直接透出（如「Nexthop has invalid gateway」），便于用户定位
	return `路由操作失败: ` + httperr.Reason(err)
}

// permissionHintText 从包装错误里取出「缺什么」的说明。
func permissionHintText(err error) string {
	msg := err.Error()
	if idx := strings.Index(msg, `: `); idx >= 0 && idx+2 < len(msg) {
		return msg[idx+2:]
	}
	return `需要 root 或 CAP_NET_ADMIN 能力`
}
