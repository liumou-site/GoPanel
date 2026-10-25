// panel.go 主程序运行信息的 gin 路由处理（GET /system/panel）。
package sysinfo

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
)

// Panel 主程序（面板进程自身）的运行信息与性能数据。
//
// @Summary 主程序运行信息
// @Description 面板进程自身的性能与运行数据：版本、运行时长、CPU 占用（相邻请求间增量采样）、内存（RSS / Go 堆）、goroutine 与线程数、GC 统计；经节点前缀访问时为该节点面板进程的数据
// @Tags system
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /system/panel [get]
func (h *Handler) Panel(c *gin.Context) {
	response.OK(c, h.svc.PanelRuntime())
}
