// Package services 服务管理域 gin 路由处理。
//
// REST 风格：
//   - GET  /api/manager/services            服务总览（环境信息 + 全部服务状态）
//   - GET  /api/manager/services/:name/config?path=  按需读取配置文件内容
//   - POST /api/manager/services/:name/:action  服务生命周期操作（白名单校验）
package services

import (
	"errors"

	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	"cnb.cool/liumou.site/GoPanel/internal/service/servicemgr"
)

// Handler 服务管理路由处理器。
type Handler struct{}

// New 创建服务管理处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.GET(`:name`, h.Show)
	g.GET(`:name/config`, h.Config)
	g.POST(`:name/:action`, h.Action)
}

// Index 服务总览：环境信息 + 清单内全部服务状态。
//
// @Summary 服务管理总览
// @Description 返回执行环境信息与清单内全部 systemd 服务状态（安装/运行/自启/版本）
// @Tags services
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/services [get]
func (h *Handler) Index(c *gin.Context) {
	response.OK(c, servicemgr.Svc.Snapshot())
}

// Show 单服务状态查询（多容器实例时支持按容器 ID 选中）。
//
// @Summary 查询单个服务状态
// @Description 返回指定服务的状态/挂载/配置数据；query container 可选容器 ID（多实例手动选择）
// @Tags services
// @Produce json
// @Param name path string true "服务名（nginx / openresty / caddy）"
// @Param container query string false "选中的容器 ID（缺省按默认选择：host 网络运行中优先）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/services/{name} [get]
func (h *Handler) Show(c *gin.Context) {
	st := servicemgr.Svc.StatusWithSelection(c.Param(`name`), c.Query(`container`))
	if st == nil {
		response.NotFound(c, serviceError(servicemgr.ErrNotFound))
		return
	}
	response.OK(c, st)
}

// Config 按需读取配置文件内容。
//
// @Summary 读取服务配置文件
// @Description 按路径白名单读取配置文件（容器服务自动经挂载映射或 Docker API 读取）
// @Tags services
// @Produce json
// @Param name query string true "服务名（nginx / openresty / caddy）"
// @Param path query string true "配置文件逻辑路径"
// @Param container query string false "选中的容器 ID（多实例手动选择）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/services/{name}/config [get]
func (h *Handler) Config(c *gin.Context) {
	name := c.Param(`name`)
	path := c.Query(`path`)
	out, err := servicemgr.Svc.ReadConfigFile(name, path, c.Query(`container`))
	if err != nil {
		c.Error(err)
		switch {
		case errors.Is(err, servicemgr.ErrNotFound):
			response.NotFound(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrInvalidInput):
			response.BadRequest(c, `路径不在该服务的配置白名单内`)
		default:
			response.ServerError(c, "读取配置失败")
		}
		return
	}
	response.OK(c, out)
}

// Action 对指定服务执行生命周期操作。
//
// @Summary 服务生命周期操作
// @Description 对指定服务执行 start / stop / restart / reload / enable / disable
// @Tags services
// @Produce json
// @Param name path string true "服务名（nginx / caddy）"
// @Param action path string true "操作（start/stop/restart/reload/enable/disable）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/services/{name}/{action} [post]
func (h *Handler) Action(c *gin.Context) {
	name := c.Param(`name`)
	action := c.Param(`action`)
	if err := servicemgr.Svc.Action(name, action); err != nil {
		c.Error(err)
		switch {
		case errors.Is(err, servicemgr.ErrInvalidInput):
			response.BadRequest(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrNotFound):
			response.NotFound(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrNotAvailable):
			response.Conflict(c, serviceError(err))
		default:
			response.ServerError(c, "服务操作失败")
		}
		return
	}
	response.OK(c, servicemgrdata.ActionResult{Name: name, Action: action, Status: servicemgr.Svc.Status(name)})
}

// serviceError 把 service 层错误翻译为友好的中文提示。
func serviceError(err error) string {
	switch {
	case errors.Is(err, servicemgr.ErrNotAvailable):
		return `当前环境未检测到 systemd，无法管理服务（二进制宿主机安装时需具备 systemd 与 root 权限）`
	case errors.Is(err, servicemgr.ErrInvalidInput):
		return `参数不合法：仅支持 start / stop / restart / reload / enable / disable`
	case errors.Is(err, servicemgr.ErrNotFound):
		return `服务不在管理清单内`
	}
	return err.Error()
}
