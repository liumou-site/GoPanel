// GoPanel 统计端独立入口（公共统计页 + /api/statistics/*）。
//
// 构建：go build -o GoPanel-statistics ./cmd/statistics
//
// 与面板入口（仓库根 main.go → internal/app）完全分开：本入口只装配统计站
// 需要的部分（统计前端产物 + 数据库 + 统计接口），不加载管理端路由、不注册
// 管理员账号，也不经过面板的命令行子命令 / 访问管控 / 任务中心。
package main

import (
	statsassets "cnb.cool/liumou178/GoPanel/frontend/statistics"
	"cnb.cool/liumou178/GoPanel/internal/statisticsapp"
)

func main() {
	statisticsapp.SetAssets(statsassets.Assets())
	statisticsapp.Run()
}
