// assets.go 前端产物注入点（管理端 SPA + 统计站 SPA）。
//
// 为什么单独成文件：go:embed 的产物由仓库根 main.go 薄壳注入，而 main.go 的
// 启动编排有行数上限（.golangci.yml funlen / tool/checkline 的 300 行）。
// 「注入什么、缺了会怎样」是完整的一段事实，集中在这里读起来比散在编排中间更清楚。
package app

import (
	"io/fs"
)

// spaAssets 管理端 SPA 资源（面板形态），由 SetAssets 注入。
// 为空时前端路由一律 404（后端 API 不受影响），便于嵌入产物缺失时定位问题。
var spaAssets fs.FS

// spaAssetsDir 管理端产物的磁盘目录（可选）：仅当目录真实存在时生效，
// 用于本地源码运行读取刚构建的 frontend/management/dist。
var spaAssetsDir = "frontend/management/dist"

// SetAssets 注入前端 SPA 资源（调用方通常传 frontend.Assets() 的 go:embed 产物）。
//
// 必须在 Main 之前调用；nil 安全（保持为空则前端路由 404）。
func SetAssets(assets fs.FS) {
	if assets != nil {
		spaAssets = assets
	}
}
