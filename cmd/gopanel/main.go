// cmd/gopanel：GoPanel 的启动入口（薄壳）。
//
// 真正的启动编排在 internal/app（参数解析、配置加载、库迁移、路由装配、服务启动），
// 本文件只做转发，使以下两种构建方式完全等价：
//
//	go build -o GoPanel .              # 仓库根（见根 main.go / README「源码构建」）
//	go build -o GoPanel ./cmd/gopanel  # 本目录
//
// 保留本入口是因为 swag 的生成命令（`swag init -g cmd/gopanel/main.go`）与
// 历史构建脚本/文档都以 cmd/gopanel 为基准路径，避免改动面外溢。
package main

import (
	"cnb.cool/liumou.site/GoPanel/frontend"
	"cnb.cool/liumou.site/GoPanel/internal/app"
)

func main() {
	app.SetAssets(frontend.Assets())
	app.Main()
}
