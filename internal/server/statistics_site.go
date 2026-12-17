// statistics_site.go 统计端（statistics 形态）的引擎装配。
//
// 统计端与面板是**两个入口**（cmd/statistics 与仓库根 main.go），本文件只负责
// 统计端进程的引擎装配。差异只落在「这个进程对外提供什么」：
//   - 面板：管理端 SPA（frontend.Assets）+ 全部业务接口（routes.go）；
//   - 统计端：公共统计页（frontend/statistics.Assets）+ /api/statistics/*。
//
// 统计端**没有管理员账号**：没有登录路由、没有鉴权中间件、没有写业务数据的接口，
// 因此这里刻意只挂「访问日志 / panic 恢复 / 安全响应头 / 请求 ID」四个与安全无关
// 的全局中间件，不装会话、不装入口守卫、不装 IP 名单（那些是面板的准入策略，
// 装到公共服务上会把统计接口一起拦掉）。
package server

import (
	"io/fs"

	"github.com/gin-gonic/gin"

	statshandler "cnb.cool/liumou178/GoPanel/internal/handler/statistics"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	statsvc "cnb.cool/liumou178/GoPanel/internal/service/statistics"
	"cnb.cool/liuyi178/library/response"
)

// StatisticsSiteOptions 统计端装配参数。
type StatisticsSiteOptions struct {
	// Assets 统计前端产物（嵌入的 frontend/statistics/dist；nil 时页面 404，接口照常）
	Assets fs.FS
	// AssetsDir 磁盘产物目录（存在时优先读取，本地源码运行热更新用）
	AssetsDir string
	// Service 统计业务服务（nil 时用默认仓库配置创建；统计端启动时传入配置里的仓库）
	Service *statsvc.Service
}

// NewStatisticsSite 创建统计端引擎（公共统计页 + 统计接口，无鉴权）。
func NewStatisticsSite(opts StatisticsSiteOptions) *gin.Engine {
	e := gin.New()
	e.Use(middleware.AccessLog(), middleware.PanicRecovery())
	e.Use(middleware.SecureHeaders())
	// 统计页是公网单包（含 ECharts），压缩是首屏体积的主要收益点
	e.Use(middleware.Compress())
	e.Use(requestid.Middleware())

	site := statsSiteAssets(opts)
	if !site.Available() {
		warnNoStatisticsAssets()
	}
	// 统计接口：上报 + 只读聚合（统计端没有「登录」这回事）
	statsSvc := opts.Service
	if statsSvc == nil {
		statsSvc = statsvc.New()
	}
	statshandler.New(statsSvc).Register(e.Group(`/api/statistics`))
	e.GET(`/healthz`, statsHealthz)
	// 前端兜底：公共统计页（SPA 路由回退 index.html）
	e.NoRoute(site.Handler())
	return e
}

// statsSiteAssets 组装统计前端的资源解析器（磁盘优先、嵌入兜底）。
func statsSiteAssets(opts StatisticsSiteOptions) *statshandler.Site {
	return statshandler.NewSite(statshandler.SiteParams{FS: opts.Assets, Dir: opts.AssetsDir})
}

// statsHealthz 统计端探活（与面板 /healthz 同信封，探针只看 HTTP 200）。
func statsHealthz(c *gin.Context) {
	response.Success(c, "操作成功", gin.H{`status`: `ok`, `service`: `statistics`})
}

// warnNoStatisticsAssets 统计前端产物缺失时的提示（页面 404，接口不受影响）。
func warnNoStatisticsAssets() {
	logger.Warn(`统计前端产物缺失：统计端只提供 API，公共统计页将返回 404（构建 frontend/statistics 后重新打包即可）`)
}
