// Package datashare 面板侧「数据共享」设置接口（系统设置 → 数据共享）。
//
// 与统计端 handler 的区别：这里是**面板自己的**设置页，走登录态；
// 统计端那套公开接口在 internal/handler/statistics，两者不共用路由组。
package datashare

import (
	"github.com/gin-gonic/gin"

	sharedata "cnb.cool/liumou178/GoPanel/internal/model/datashare"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/datashare"
)

// Handler 数据共享设置处理器。
type Handler struct{}

// New 创建处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/datashare`, h.Status)
	g.POST(`/datashare`, h.Save)
	g.POST(`/datashare/report`, h.ReportNow)
}

// Status 查询数据共享状态。
//
// @Summary 数据共享状态
// @Description 返回是否参与数据共享、上报地址、本机安装 ID 与最近上报结果
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/datashare [get]
func (h *Handler) Status(c *gin.Context) {
	response.Success(c, "操作成功", datashare.Svc.Status())
}

// Save 保存数据共享设置。
//
// @Summary 保存数据共享设置
// @Description 开启 / 关闭数据共享并设置上报的统计端地址（留空回退官方地址）；开启后立即恢复上报循环
// @Tags settings
// @Accept json
// @Produce json
// @Param body body sharedata.SaveRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误 / 地址非法"
// @Router /manager/settings/datashare [post]
func (h *Handler) Save(c *gin.Context) {
	req := &sharedata.SaveRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := datashare.SettingsSave(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	reporter := datashare.Svc
	if reporter == nil {
		response.Success(c, "操作成功", cfg)
		return
	}
	// 关闭 → 上报循环下一轮自行退出；开启 → 立刻重启循环（Start 幂等）
	if cfg.Share {
		reporter.EnsureStarted()
	}
	response.Success(c, "操作成功", reporter.Status())
}

// ReportNow 立即上报一次（设置页「立即上报」按钮，便于当场验证地址是否可用）。
//
// @Summary 立即上报
// @Description 立刻向统计端上报一次（用于验证地址与连通性）；未开启数据共享时直接返回失败
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "上报失败"
// @Router /manager/settings/datashare/report [post]
func (h *Handler) ReportNow(c *gin.Context) {
	reporter := datashare.Svc
	if reporter == nil {
		response.BadRequest(c, `上报器尚未初始化`)
		return
	}
	if !datashare.SettingsGet().Share {
		response.BadRequest(c, `数据共享已关闭，未上报任何数据`)
		return
	}
	if !reporter.ReportNow(c.Request.Context(), `heartbeat`) {
		response.BadRequest(c, `上报失败：`+reporter.Status().LastError)
		return
	}
	response.Success(c, "操作成功", reporter.Status())
}
