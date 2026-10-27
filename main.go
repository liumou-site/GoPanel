// GoPanel 根入口（薄壳）。
//
// 用法：
//
//	gopanel                             # 配置文件默认 config/config.toml，缺失时由环境变量驱动
//	gopanel -c config/config.toml       # 指定配置文件
//	gopanel -config config/config.toml  # 同上（长参数形式）
//	gopanel -version                    # 输出版本
//	gopanel -node-join=<地址> -node-token=<令牌>  # 把本机注册为某主节点的子节点
//
// 参数解析规则（环境变量优先，避免命令行参数不一致导致启动失败）：
//   - 环境变量优先：GOPANEL_CONFIG / GOPANEL_CONFIG_FILE（以及旧名
//     GOPANEL_CONF_DIR）优先于命令行参数；GOPANEL_VERSION=1/true 等价于 -version。
//   - 命令行只接受 -c / -config / -version：值必须用 `=` 传入（如 `-c=config/config.toml`）。
//     旧编排里的裸 `-c config/config.yaml` / `-p 12395` 等空格分隔写法会被忽略，
//     参数值随环境变量、配置文件与内置默认值决定，不会因未知 flag 直接退出容器。
//   - 服务管理类命令支持省略横线的子命令写法（`gopanel uninstall`、`gopanel status`），
//     与 `-uninstall` / `-service status` 等价；无法识别的裸词会明确提示，
//     不会静默退化成「按默认方式启动服务」。
//   - 帮助信息仍可用：-h / --help / help。
//
// 本文件只做两件事：解析入口参数、把前端 SPA 交给 internal/app 启动编排。
//   - SPA 嵌入在 frontend 包（frontend/embed.go，`//go:embed all:management/dist`），
//     因此「前端产物 → embed 目录」不需要任何复制：vite 输出什么，嵌入的就是什么。
//   - 前端 HTTP 处理器在 internal/handler/frontend（只依赖 gin），资源由本文件注入，
//     因此「根包 → internal/server → 根包」的 import cycle 不会出现。
//
// 唯一构建入口：go build -o GoPanel .
//
// Swagger 接口文档（swag init -g main.go -o docs --parseDependency --parseInternal）：
// 文档信息注解集中在 internal/app/app.go，各接口的 @Summary/@Router 注解就近写在各 handler 上；
// 本薄壳不参与文档生成。
package main

import (
	"cnb.cool/liumou178/GoPanel/frontend"
	"cnb.cool/liumou178/GoPanel/internal/app"
)

// assets SPA 文件系统：go:embed 的管理端产物（frontend.Assets()），
// 由 internal/app 透传给 internal/server 注册到 NoRoute
var assets = frontend.Assets()

// statsAssets 统计站 SPA 文件系统：统计端形态（[statistics] enabled）下
// 由它提供公共统计页；面板形态不使用（面板自己那套是 assets）。
var statsAssets = frontend.StatisticsAssets()

func main() {
	app.SetAssets(assets)
	app.SetStatisticsAssets(statsAssets)
	app.Main()
}
