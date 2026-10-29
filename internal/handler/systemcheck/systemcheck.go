// Package systemcheck 宿主机体检域 gin 路由处理（GET /system/check）。
//
// 只读域：一次请求返回四类体检结论（挂载持久化 / 防火墙 / 磁盘 / inode），
// 不提供任何会改动宿主机状态的动作。
package systemcheck

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
)

// Handler 体检域路由处理器。
type Handler struct{}

// New 创建体检处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`check`, h.Check)
	g.POST(`check`, h.Recheck)
}

// Check 宿主机体检结果（读缓存）。
//
// @Summary 宿主机体检
// @Description 返回宿主机体检结论：挂载点是否写入 /etc/fstab、防火墙是否开启、各挂载点磁盘容量与 inode 使用率；结果缓存 30 秒
// @Tags system
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /system/check [get]
func (h *Handler) Check(c *gin.Context) {
	response.OK(c, systemchecksvc.CachedReport())
}

// Recheck 强制重新体检（跳过缓存）。
//
// @Summary 宿主机体检（忽略缓存）
// @Description 忽略 30 秒缓存重新采集，供页面「重新体检」按钮使用
// @Tags system
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /system/check [post]
func (h *Handler) Recheck(c *gin.Context) {
	response.OK(c, systemchecksvc.ForceCollect())
}
