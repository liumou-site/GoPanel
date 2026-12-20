// panel.go 主程序运行信息的 gin 路由处理（GET /system/panel）。
package sysinfo

import (
	"errors"
	"net/http"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	"cnb.cool/liuyi178/library/response"
)

// Panel 主程序（面板进程自身）的运行信息与性能数据。
//
// @Summary 主程序运行信息
// @Description 面板进程自身的性能与运行数据：版本、运行时长、CPU 占用（相邻请求间增量采样）、内存（RSS / Go 堆）、goroutine 与线程数、GC 统计；经节点前缀访问时为该节点面板进程的数据
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/panel [get]
func (h *Handler) Panel(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.PanelRuntime())
}

// PanelStream 主程序运行信息实时流（一次性票据鉴权，注册在免登录路由组）。
//
// @Summary 主程序运行信息流
// @Description 通过一次性票据建立 WebSocket，服务端按间隔推送面板进程运行信息（CPU / 内存 / goroutine / GC 等，首帧立即下发）
// @Tags system
// @Param ticket query string true "一次性连接票据"
// @Success 101 {string} string "切换为 WebSocket"
// @Failure 403 {string} string "票据无效或已过期"
// @Router /system/panel_stream [get]
func (h *Handler) PanelStream(c *gin.Context) {
	if err := h.svc.ServePanelStream(c.Writer, c.Request); err != nil {
		if c.Writer.Written() {
			return
		}
		if errors.Is(err, sysinfosvc.ErrMetricsTicketInvalid) ||
			errors.Is(err, sysinfosvc.ErrMetricsTicketExpired) {
			response.ErrorResponse(c, http.StatusForbidden, err.Error())
			return
		}
		httperr.Internal(c, err)
	}
}
