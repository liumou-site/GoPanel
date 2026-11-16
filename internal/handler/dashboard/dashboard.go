// Package dashboard 首页仪表盘统计域 gin 路由处理。
package dashboard

import (
	"github.com/gin-gonic/gin"

	dashboarddata "cnb.cool/liumou178/GoPanel/internal/model/dashboard"
	"cnb.cool/liumou178/GoPanel/internal/response"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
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
	g.GET(`check`, h.Check)
}

// Check 首页体检总分卡片。
//
// @Summary 首页体检总分
// @Description 返回「本机 + 全部在线受管节点」的体检分值总览：平均分、最低分节点、等级、
// @Description 各节点必须处理/建议处理条数合计与采集失败节点数。
// @Description 一台都没采到时 available=false（不返回好看的分数）。
// @Tags dashboard
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /dashboard/check [get]
func (h *Handler) Check(c *gin.Context) {
	response.OK(c, checkSummaryOf(h.svc.CheckOverview()))
}

// Summary 首页资源统计。
//
// @Summary 首页资源统计
// @Description 返回面板实际业务资源数量（反向代理、SSL 证书、上游组、后端节点、主机节点、
// @Description 堡垒机主机、DNS 账号、数据库实例、应用数据库、已安装应用、Docker 容器/镜像）。
// @Description 应用数据库为纳管实例内的库记录合计（口径不同：它不是实例数，也不是商店收录应用数）。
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

// checkSummaryOf 把体检总览折算成首页卡片摘要（字段裁剪到卡片真正要用的那些）。
//
// 裁剪理由：/dashboard/check 会被首页卡片短周期轮询，逐节点的完整报告
// （每台几十条体检项）没必要塞进这里，点开卡片去看 /system/check/nodes 即可。
func checkSummaryOf(overview *systemchecksvc.NodeSummary) *dashboarddata.CheckSummary {
	out := &dashboarddata.CheckSummary{
		Nodes:    overview.Total,
		Failed:   overview.Failed,
		MinScore: overview.MinScore,
		MinName:  overview.MinNode,
		Score:    overview.AvgScore,
		Grade:    overview.Grade,
	}
	if overview.Available == 0 {
		// 一台都没采到：等级显式置 unknown，分值不可用（与体检页口径一致）
		out.Grade = systemchecksvc.GradeUnknown
		return out
	}
	out.Available = true
	for _, item := range overview.Items {
		if !item.Status || item.Report == nil {
			continue
		}
		out.Error += item.Report.Error
		out.Warning += item.Report.Warning
	}
	return out
}
