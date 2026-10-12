// Package dashboard 首页仪表盘统计域 gin 路由处理。
package dashboard

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dashboardsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/dashboard"
)

// Handler 仪表盘统计路由处理器。
type Handler struct {
	svc *dashboardsvc.Service // 仪表盘业务服务（首页资源数量统计）
}

// New 创建仪表盘处理器。
func New(svc *dashboardsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`summary`, h.Summary)
}

// Summary 首页资源统计。
//
// @Summary 首页资源统计
// @Description 返回面板实际业务资源数量（反向代理、SSL 证书、上游组、后端节点、主机节点、
// @Description 堡垒机主机、DNS 账号、数据库实例、已安装应用、Docker 容器/镜像）。
// @Description Docker 引擎未安装或不可达时 docker_available=false 且 Docker 数值为 0，其余统计照常返回。
// @Tags dashboard
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /dashboard/summary [get]
func (h *Handler) Summary(c *gin.Context) {
	data, err := h.svc.Summary()
	if err != nil {
		response.ServerError(c, "获取资源统计失败: "+err.Error())
		return
	}
	response.OK(c, data)
}
