// Package systemcheck 宿主机体检域 gin 路由处理（GET /system/check）。
//
// 体检结论是只读域：一次请求返回五类体检结论（挂载持久化 / 防火墙 / 磁盘 /
// inode / ESP）与总体分值。check/config/ 下挂体检问题对应的**配置接口**
// （如 journald 日志上限）：体检页的「去配置」直接调用并生效，不再跳别的
// 页面。agent 链（RegisterAgent）仍保持纯只读 —— 配置动作只作用于面板所在
// 宿主机，不通过节点代理下发。
//
// 多节点总览挂在 /system/check/nodes：主节点逐节点取各受管节点自己的
// /system/check，横向给出「本机 + 全部受管节点」的分值总览。汇总口径只有
// service/systemcheck/overview.go 一处实现，首页卡片也用同一份。
package systemcheck

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
)

// Handler 体检域路由处理器。
type Handler struct {
	// nodes 多主机节点能力（nil = 单机部署，总览只含本机）
	nodes systemchecksvc.NodeLister
}

// New 创建体检处理器（单机口径：多节点总览只含本机）。
func New() *Handler { return &Handler{} }

// NewWithNodes 创建带多节点总览能力的处理器。
func NewWithNodes(nodes systemchecksvc.NodeLister) *Handler { return &Handler{nodes: nodes} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`check`, h.Check)
	g.POST(`check`, h.Recheck)
	g.GET(`check/nodes`, h.Nodes)
	g.GET(`check/config/journal`, h.JournalConfigGet)
	g.POST(`check/config/journal`, h.JournalConfigSave)
}

// RegisterAgent 把体检挂到节点 agent 链（供主节点反代取该节点的体检结论）。
//
// 只挂两个只读端点：多节点总览只需要「节点自己的结论」。`check/nodes` 不挂 ——
// 那是主节点视角的横向聚合，在子节点上再聚合一次会变成「节点的节点」，
// 与「最多两级节点」的硬边界冲突。
func (h *Handler) RegisterAgent(g *gin.RouterGroup) {
	g.GET(`check`, h.Check)
	g.POST(`check`, h.Recheck)
}

// Check 宿主机体检结果（读缓存）。
//
// @Summary 宿主机体检
// @Description 返回宿主机体检结论：挂载点是否写入 /etc/fstab、防火墙是否开启、各挂载点磁盘容量与 inode 使用率、ESP / 引导分区，以及 0~100 的总体分值与各维度明细；结果缓存 30 秒
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/check [get]
func (h *Handler) Check(c *gin.Context) {
	response.Success(c, "操作成功", systemchecksvc.CachedReport())
}

// Recheck 强制重新体检（跳过缓存）。
//
// @Summary 宿主机体检（忽略缓存）
// @Description 忽略 30 秒缓存重新采集，供页面「重新体检」按钮使用
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/check [post]
func (h *Handler) Recheck(c *gin.Context) {
	response.Success(c, "操作成功", systemchecksvc.ForceCollect())
}

// Nodes 多节点体检总览（本机 + 全部在线受管节点）。
//
// @Summary 多节点体检总览
// @Description 并发采集本机与全部在线受管节点的体检结论，返回逐节点分值、平均分与最低分；单节点不可达只影响该行，不阻断其余节点
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/check/nodes [get]
func (h *Handler) Nodes(c *gin.Context) {
	response.Success(c, "操作成功", systemchecksvc.AggregateOverview(h.nodes))
}
