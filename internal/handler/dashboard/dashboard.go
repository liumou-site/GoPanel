// Package dashboard 首页仪表盘统计域 gin 路由处理。
package dashboard

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	dashboarddata "cnb.cool/liumou178/GoPanel/internal/model/dashboard"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
	"cnb.cool/liuyi178/library/response"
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
	g.POST(`check`, h.CheckRefresh)
}

// Check 首页体检总分卡片。
//
// @Summary 首页体检总分
// @Description 返回「本机 + 全部在线受管节点」的体检分值总览：平均分、最低分节点、等级、
// @Description 各节点必须处理/建议处理条数合计与采集失败节点数，以及本次体检完成时间
// @Description collected_at（Unix 秒）。
// @Description **默认读上一次体检结果（快照），不触发采集**：只有从来没有成功结果时
// @Description 才真正采一轮；需要最新结论请调 POST /dashboard/check。
// @Description 一台都没采到时 available=false（不返回好看的分数）。
// @Tags dashboard
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dashboard/check [get]
func (h *Handler) Check(c *gin.Context) {
	response.Success(c, "操作成功", checkSummaryOf(h.svc.CheckOverview()))
}

// CheckRefresh 首页「重新体检」：强制采集并更新快照。
//
// @Summary 首页重新体检
// @Description 跳过缓存重新采集「本机 + 全部在线受管节点」，结果写入快照并返回，
// @Description 之后的 GET /dashboard/check 会直接展示这次结论与完成时间。
// @Description 采集耗时随节点数增长（单节点失败只影响该行），失败节点数见 failed。
// @Tags dashboard
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dashboard/check [post]
func (h *Handler) CheckRefresh(c *gin.Context) {
	response.Success(c, "操作成功", checkSummaryOf(h.svc.RefreshCheckOverview()))
}

// Summary 首页资源统计。
//
// @Summary 首页资源统计
// @Description 返回面板实际业务资源数量（反向代理、SSL 证书、上游组、后端节点、主机节点、
// @Description 堡垒机主机、DNS 账号、数据库实例、应用数据库、已安装应用、AI 平台资产、Docker 容器/镜像）。
// @Description 应用数据库为纳管实例内的库记录合计（口径不同：它不是实例数，也不是商店收录应用数）。
// @Description AI 账户的连接正常 / 异常口径与 AI 账户页一致（ok / failed），未检测由调用方用总数推导。
// @Description Docker 引擎未安装或不可达时 docker_available=false 且 Docker 数值为 0，其余统计照常返回。
// @Tags dashboard
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dashboard/summary [get]
func (h *Handler) Summary(c *gin.Context) {
	data, err := h.svc.Summary()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", data)
}

// checkSummaryOf 把体检总览折算成首页卡片摘要（字段裁剪到卡片真正要用的那些）。
//
// 裁剪理由：/dashboard/check 会被首页卡片短周期轮询，逐节点的完整报告
// （每台几十条体检项）没必要塞进这里，点开卡片去看 /system/check/nodes 即可。
func checkSummaryOf(overview *systemchecksvc.NodeSummary) *dashboarddata.CheckSummary {
	out := &dashboarddata.CheckSummary{
		Nodes:       overview.Total,
		Failed:      overview.Failed,
		MinScore:    overview.MinScore,
		MinName:     overview.MinNode,
		Score:       overview.AvgScore,
		Grade:       overview.Grade,
		CollectedAt: overview.CollectedAt,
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
