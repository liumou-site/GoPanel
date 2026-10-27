// statistics_site.go 统计端形态的启动分支（[statistics] enabled = true）。
//
// 同一个二进制有两种用法，分清这一点是读本文件的前提：
//   - 面板：internal/app/main.go 的完整装配（业务域 + 管理端 SPA）；
//   - 统计端：只有公共统计页 + /api/statistics/*，没有登录、没有业务域。
//
// 单独成文件的理由与 routes.go 同源：main.go 的启动编排已有行数上限
// （.golangci.yml funlen / tool/checkline 的 300 行），统计端只是编排里的
// **一个分支**，把它按「一整段可独立阅读的逻辑」拆出来，主线才不被淹没。
package app

import (
	"fmt"
	"io/fs"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/server"
)

// spaStatsAssets 统计前端产物（统计端形态的公共统计页），由 SetStatisticsAssets 注入。
var spaStatsAssets fs.FS

// spaStatsDir 统计前端的磁盘产物目录（可选，存在的目录优先读取：本地源码运行热更新）。
var spaStatsDir = "frontend/statistics/dist"

// SetStatisticsAssets 注入统计前端产物（调用方通常传 frontend.StatisticsAssets()）。
// 与 SetAssets 同口径：nil 安全，缺失时统计端只提供接口。
func SetStatisticsAssets(assets fs.FS) {
	if assets != nil {
		spaStatsAssets = assets
	}
}

// runStatisticsSite 以统计端形态运行（公共统计页 + 上报/查询接口）。
//
// 与面板形态的差别只在「对外提供什么」：不装配业务域、不需要管理员账号，
// 监听端口也独立（[statistics] port，缺省 12396），启动日志里明确打出该端口，
// 便于与面板形态区分（同机部署时两者端口不同）。
func runStatisticsSite(cfg *config.Config) int {
	logger.Info(`以统计端形态启动（公共统计页 + /api/statistics/*）`,
		zap.Int(`port`, cfg.Statistics.Port))
	if spaStatsAssets == nil {
		logger.Warn(`统计前端产物未注入：只提供接口，公共统计页返回 404`)
	}
	engine := server.NewStatisticsSite(server.StatisticsSiteOptions{
		Assets:    spaStatsAssets,
		AssetsDir: spaStatsDir,
	})
	if err := server.Run(&server.Server{Engine: engine}, fmt.Sprintf(`:%d`, cfg.Statistics.Port), nil); err != nil {
		logger.Error(`统计端服务退出异常`, zap.Error(err))
		return 1
	}
	return 0
}
