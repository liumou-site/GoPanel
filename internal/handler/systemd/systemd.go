// Package systemd systemd 原生 service 单元管理路由。
//
// REST：
//   - GET  /api/manager/systemd             全部 .service 单元（运行态 + unit file 自启态）
//   - GET  /api/manager/systemd/:name       单 unit 详情（status + 最近日志）
//   - POST /api/manager/systemd/:name/:action  start/stop/restart/reload/enable/disable
package systemd

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	"cnb.cool/liuyi178/library/response"
)

// Handler systemd 单元管理处理器。
type Handler struct{}

// New 创建处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.GET(`/:name`, h.Show)
	g.POST(`/:name/:action`, h.Action)
}

// Index 全部 .service 单元。
//
// @Summary systemd 服务列表
// @Description 合并已加载 unit 与 unit file，返回运行态、自启态与是否可操作
// @Tags systemd
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/systemd [get]
func (h *Handler) Index(c *gin.Context) {
	response.Success(c, "操作成功", servicemgr.Svc.SystemdInventory())
}

// Show 单 unit 详情。
//
// @Summary systemd 服务详情
// @Description 返回 unit 属性、systemctl status 原始输出与最近 100 行 journalctl 日志
// @Tags systemd
// @Produce json
// @Param name path string true "unit 名（如 nginx.service）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "unit 不存在"
// @Router /manager/systemd/{name} [get]
func (h *Handler) Show(c *gin.Context) {
	detail, err := servicemgr.Svc.SystemdDetail(c.Param(`name`))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", detail)
}

// Action 生命周期操作。
//
// @Summary systemd 服务操作
// @Description 对指定 unit 执行 start / stop / restart / reload / enable / disable
// @Tags systemd
// @Produce json
// @Param name path string true "unit 名（如 nginx.service）"
// @Param action path string true "操作（start/stop/restart/reload/enable/disable）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "unit 名或操作不合法"
// @Failure 404 {object} response.Response "unit 不存在"
// @Failure 409 {object} response.Response "当前环境无 systemd"
// @Router /manager/systemd/{name}/{action} [post]
func (h *Handler) Action(c *gin.Context) {
	result, err := servicemgr.Svc.SystemdAction(c.Param(`name`), c.Param(`action`))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}

// writeError 把 service 层错误映射为 HTTP 状态与可读提示。
func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, servicemgr.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	case errors.Is(err, servicemgr.ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, servicemgr.ErrNotAvailable):
		response.Conflict(c, err.Error())
	default:
		// 启动 / 重启失败属于执行结果，保留 systemctl 的具体输出供页面直接展示
		httperr.Internal(c, err)
	}
}
