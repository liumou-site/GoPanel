// Package services 服务管理域 gin 路由处理。
//
// REST 风格：
//   - GET  /api/manager/services            服务总览（环境信息 + 全部服务状态）
//   - GET  /api/manager/services/:name/config?path=  按需读取配置文件内容
//   - GET  /api/manager/services/fail2ban/jails      Fail2ban 封禁概览
//   - POST /api/manager/services/install             服务在线安装（后台任务）
//   - POST /api/manager/services/:name/:action  服务生命周期操作（白名单校验）
package services

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	"cnb.cool/liuyi178/library/response"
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
	g.GET(`:name/jails`, h.Fail2banJails)
	g.POST(`install`, h.Install)
	g.POST(`:name/:action`, h.Action)
}

// Index 服务总览：环境信息 + 清单内全部服务状态。
//
// @Summary 服务管理总览
// @Description 返回执行环境信息与清单内全部服务状态（原生与容器统一探测：安装/运行/自启/版本/配置）；容器生命周期由容器管理负责
// @Tags services
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/services [get]
func (h *Handler) Index(c *gin.Context) {
	response.Success(c, "操作成功", servicemgr.Svc.Snapshot())
}

// Show 单服务状态查询（容器感知口径）。
//
// @Summary 查询单个服务状态
// @Description 返回指定服务的状态与配置数据（原生安装与容器实例统一探测，容器运行中优先展示容器形态）
// @Tags services
// @Produce json
// @Param name path string true "服务名（nginx / openresty / caddy / fail2ban）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/services/{name} [get]
func (h *Handler) Show(c *gin.Context) {
	st := servicemgr.Svc.Status(c.Param(`name`))
	if st == nil {
		response.NotFound(c, serviceError(servicemgr.ErrNotFound))
		return
	}
	response.Success(c, "操作成功", st)
}

// Install 创建宿主机服务在线安装任务（glpm 探测包管理器，安装输出经任务日志实时回传）。
//
// @Summary 在线安装服务
// @Description 支持的服务：caddy / nginx / fail2ban；创建后台安装任务并返回任务 ID（弹窗轮询任务详情展示安装输出）
// @Tags services
// @Accept json
// @Produce json
// @Param body body servicemgr.InstallRequest true "安装参数（服务名）"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 400 {object} response.Response "服务不支持在线安装 / 已安装 / 参数错误"
// @Failure 409 {object} response.Response "环境不满足（非 root）"
// @Router /manager/services/install [post]
func (h *Handler) Install(c *gin.Context) {
	var req servicemgrdata.InstallRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.Compare(strings.TrimSpace(req.Name), ``) == 0 {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误：需要服务名（name）")
		return
	}
	taskID, err := servicemgr.Svc.InstallTask(strings.TrimSpace(req.Name))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, servicemgr.ErrNotFound),
		errors.Is(err, servicemgr.ErrInvalidInput):
		response.BadRequest(c, serviceError(err))
	case errors.Is(err, servicemgr.ErrNotAvailable),
		errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, serviceError(err))
	default:
		httperr.Internal(c, err)
	}
}

// Fail2banJails 查询 Fail2ban 全部 jail 的封禁概览。
//
// @Summary Fail2ban 封禁概览
// @Description 返回各 jail 的当前/累计封禁数与封禁 IP 清单（fail2ban-client status 解析）
// @Tags services
// @Produce json
// @Param name path string true "服务名（固定 fail2ban）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "仅支持 fail2ban"
// @Failure 404 {object} response.Response "Fail2ban 未安装"
// @Router /manager/services/{name}/jails [get]
func (h *Handler) Fail2banJails(c *gin.Context) {
	if strings.Compare(c.Param(`name`), `fail2ban`) != 0 {
		response.BadRequest(c, "封禁概览仅支持 fail2ban 服务")
		return
	}
	overview, err := servicemgr.Svc.Fail2banOverview()
	switch {
	case err == nil:
		response.Success(c, "操作成功", overview)
	case errors.Is(err, servicemgr.ErrNotFound):
		response.NotFound(c, serviceError(err))
	default:
		httperr.Internal(c, err)
	}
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
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/services/{name}/config [get]
func (h *Handler) Config(c *gin.Context) {
	name := c.Param(`name`)
	path := c.Query(`path`)
	out, err := servicemgr.Svc.ReadConfigFile(name, path, c.Query(`container`))
	if err != nil {
		_ = c.Error(err)
		switch {
		case errors.Is(err, servicemgr.ErrNotFound):
			response.NotFound(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrInvalidInput):
			response.BadRequest(c, `路径不在该服务的配置白名单内`)
		default:
			httperr.Failure(c, "读取配置失败", err)
		}
		return
	}
	response.Success(c, "操作成功", out)
}

// Action 对指定服务执行生命周期操作。
//
// @Summary 服务生命周期操作
// @Description 对指定服务执行 start / stop / restart / reload / enable / disable
// @Tags services
// @Produce json
// @Param name path string true "服务名（nginx / caddy）"
// @Param action path string true "操作（start/stop/restart/reload/enable/disable）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/services/{name}/{action} [post]
func (h *Handler) Action(c *gin.Context) {
	name := c.Param(`name`)
	action := c.Param(`action`)
	if err := servicemgr.Svc.Action(name, action); err != nil {
		_ = c.Error(err)
		switch {
		case errors.Is(err, servicemgr.ErrInvalidInput):
			response.BadRequest(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrNotFound):
			response.NotFound(c, serviceError(err))
		case errors.Is(err, servicemgr.ErrNotAvailable):
			response.Conflict(c, serviceError(err))
		default:
			httperr.Failure(c, "服务操作失败", err)
		}
		return
	}
	response.Success(c, "操作成功", servicemgrdata.ActionResult{Name: name, Action: action, Status: servicemgr.Svc.Status(name)})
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
	return httperr.Reason(err)
}
