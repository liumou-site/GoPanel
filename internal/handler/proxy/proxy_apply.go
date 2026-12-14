// proxy_apply.go 反向代理域：站点目标服务探测、扫描同步与启停。
//
// 同步模型（无独立「落盘」动作）：新增 / 编辑站点即时写盘并重载；
// 本文件提供目标列表、启动 / 手动扫描入库与站点启停入口。
package proxy

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
	"cnb.cool/liuyi178/library/response"
)

// Targets 列出站点可部署的目标服务（native + docker 两类形态）。
//
// @Summary 站点目标服务列表
// @Description 探测本机可用 Web 服务（宿主机安装与容器运行分别列出），返回配置目录、可写性与运行状态
// @Tags proxy
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /proxy/targets [get]
func (h *Handler) Targets(c *gin.Context) {
	response.Success(c, "操作成功", websvcsrv.Targets())
}

// Scan 扫描已安装 Web 服务的站点片段并同步到站点库（磁盘 → 库）。
//
// @Summary 扫描同步站点
// @Description 解析已安装 Web 服务的站点配置目录，外部创建的站点自动入库纳管，配置文件已消失的记录一并清理
// @Tags proxy
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /proxy/scan [post]
func (h *Handler) Scan(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.SyncSites())
}

// toggleRequest 启停请求体。
type toggleRequest struct {
	// 目标状态：true=启用（配置改名回原名），false=停用（配置改名 .disabled）
	Active *bool `json:"active"`
}

// Toggle 启用 / 停用站点（配置文件改名下线 / 上线并重载服务）。
//
// @Summary 启用 / 停用站点
// @Description 停用把站点配置文件改名 .disabled 并重载；启用改回原名，检查未通过自动回滚。站点从未写盘（遗留草稿）时仅切换库内状态
// @Tags proxy
// @Accept json
// @Produce json
// @Param id path int true "站点ID"
// @Param body body toggleRequest true "目标状态"
// @Success 200 {object} response.Response "操作成功"
// @Router /proxy/{id}/toggle [post]
func (h *Handler) Toggle(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	var req toggleRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Active == nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误：active 必填（true=启用 / false=停用）")
		return
	}
	m, err := h.svc.Toggle(uuid, *req.Active)
	if err != nil {
		response.BadRequest(c, "切换站点状态失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", m)
}
