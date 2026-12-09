// GoPanel 面板根入口（package main）：传参 + 调用 internal/app 启动编排。
//
// 用法：
//
//	gopanel                             # 配置文件默认 /etc/gopanel/config.toml，缺失时由环境变量驱动
//	gopanel -c /etc/gopanel/config.toml # 指定配置文件
//	gopanel -p=8080                     # 临时指定监听端口（调试用，不落盘）
//	gopanel -version                    # 输出版本
//	gopanel -node-join=<地址> -node-token=<令牌>  # 把本机注册为某主节点的子节点
//	gopanel uninstall                   # 卸载系统服务（等价 -uninstall，子命令写法）
//	gopanel apikey create --name ci     # 命令行创建 API Key（curl 接口测试用）
//
// 传参职责在本文件与 cli_flags.go / usage.go（同属根包）：
//   - 本文件：parseArgs + applyToOptions（pflag 解析结果 → app.Options）+ 入口编排
//     （help 打印 / 非法端口退出码 2 / GOPANEL_SERVER_PORT 注入）；
//   - cli_flags.go：单横线写法归一（单横线长选项 / 裸词子命令）+ FlagSet 定义；
//   - usage.go：帮助文本。
//
// 解析行为契约（详见 cli_flags.go）：
//   - 端口显式传参优先：-p/--port 覆盖环境变量 GOPANEL_SERVER_PORT（flag 默认值），
//     实现临时修改调试（当前进程生效不落盘）；持久化修改由 config.toml 承载。
//   - 其余取值环境变量优先：GOPANEL_CONFIG 优先于命令行参数；
//     GOPANEL_VERSION=1/true 等价于 -version。
//   - 带值选项推荐 `-key=value`；-service 与 -p 额外支持空格分隔
//     （-service status / -p 8080），其余空格写法一律忽略（历史编排遗留写法容错）。
//   - 服务管理类命令支持省略横线的子命令写法（`gopanel uninstall`、`gopanel status`），
//     与 `-uninstall` / `-service status` 等价；无法识别的裸词会明确提示，
//     不会静默退化成「按默认方式启动服务」。
//   - 未知参数容忍（仅提示，不阻断启动）；帮助信息：-h / --help / help。
//
// 统计端不在本入口：它是独立二进制 cmd/statistics（go build -o GoPanel-statistics
// ./cmd/statistics），只提供公共统计页 + /api/statistics/*。两个入口各自嵌入
// 自己的前端产物，互不加载对方的资源。
//
// 面板构建入口：go build -o GoPanel .
//
// SPA 嵌入在 frontend 包（frontend/embed.go，`//go:embed all:management/dist`），
// 因此「前端产物 → embed 目录」不需要任何复制：vite 输出什么，嵌入的就是什么；
// 前端 HTTP 处理器在 internal/handler/frontend（只依赖 gin），资源由本文件注入，
// 因此「根包 → internal/server → 根包」的 import cycle 不会出现。
//
// Swagger 接口文档（swag init -g main.go -o docs --parseDependency --parseInternal）：
// 文档信息注解集中在 internal/app/app.go，各接口的 @Summary/@Router 注解就近写在各 handler 上；
// 本入口不参与文档生成。
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	flag "github.com/spf13/pflag"

	"cnb.cool/liumou178/GoPanel/frontend"
	"cnb.cool/liumou178/GoPanel/internal/app"
	"cnb.cool/liumou178/GoPanel/internal/config"
)

// assets 管理端 SPA 文件系统：go:embed 的管理端产物（frontend.Assets()），
// 由 internal/app 透传给 internal/server 注册到 NoRoute。
var assets = frontend.Assets()

func main() {
	// ---------- 0. API Key 子命令：不启动服务，直接读写配置库 ----------
	// 必须在 parseArgs 之前拦截：normalizeArgs 会把未知裸词当成容错提示，
	// 那样 `gopanel apikey create` 会被静默当成「启动服务」。
	if len(os.Args) > 1 && strings.Compare(os.Args[1], app.APIKeyCommandName) == 0 {
		os.Exit(app.RunAPIKeyCommand(os.Args[2:]))
	}

	// ---------- 1. 解析命令行参数（-c / -config / -version 等，见 cli_flags.go） ----------
	opts := parseArgs(os.Args[1:])
	if opts.Help {
		printUsage()
		return
	}

	// ---------- 2. 端口生效：CLI 显式传参覆盖环境变量默认值 ----------
	// 取值优先级：CLI -p > GOPANEL_SERVER_PORT（flag 默认值，envPortDefault）>
	// 配置文件 > 内置 12395。显式传参时注入 GOPANEL_SERVER_PORT，让所有读配置的
	// 链路（-se 打印访问地址、-install 的防火墙放行与访问地址打印、正常
	// 启动监听）取到同一个生效端口；未传参时不注入——环境变量经 viper
	// 接线（bindings.go）本来就优先于配置文件，-se 打印的即是生效端口。
	if opts.PortInvalid {
		_, _ = fmt.Fprintln(os.Stderr, "端口参数非法: -p/--port 需为 1-65535 的整数")
		os.Exit(2)
	}
	if opts.PortSet {
		_ = os.Setenv(config.EnvServerPort, strconv.Itoa(opts.Port))
	}

	// ---------- 3. 注入 SPA 并启动（internal/app 启动编排） ----------
	app.SetAssets(assets)
	app.Main(opts)
}

// usageHeader / printUsage 帮助输出：选项列表由 pflag 按 flag 定义自动生成
// （fs.PrintDefaults，usage 说明写在 cli_flags.go 的定义处，是唯一事实来源），
// 只保留用法行与子命令提示两行静态说明，避免手写文档与实现漂移。
const usageHeader = `GoPanel 面板（管理端 + 全部业务接口）

用法:
  gopanel [选项]
  gopanel <子命令>          install / uninstall / status / start / stop / restart / version / upgrade / help
  gopanel apikey <create|list>  命令行管理 API Key（不启动服务）

选项:
`

func printUsage() {
	// 解析用 FlagSet 的输出被导向 io.Discard（报错由 parseArgs 统一接管），
	// 帮助输出前临时切回 stdout
	fs := newFlagSet()
	fs.SetOutput(os.Stdout)
	_, _ = fmt.Fprint(os.Stdout, usageHeader)
	fs.PrintDefaults()
}

// parseArgs 解析命令行参数：先经 normalizeArgs 把单横线写法（单横线长选项 /
// 裸词子命令 / 别名）归一为 pflag 规范形式，再由 pflag 解析并填充 app.Options。
//
// pflag 解析错误的处置（保持旧解析器的容错基调）：
//   - port 相关（非法值 / 缺值）→ PortInvalid：main() 报错退出码 2；
//   - service 缺动作名 → ServiceInvalid：runServiceCommand 报错；
//   - 其余（未知 flag 等）→ 提示后容忍，不阻断启动（脚本透传容错）。
//
// 已解析成功的参数在出错时仍然保留（pflag 中止前的 flag 状态可用），
// 例如 `-p=8080 -service` 同时得到端口与「缺动作名」两个结果。
func parseArgs(args []string) app.Options {
	fs := newFlagSet()
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		opts := applyToOptions(fs)
		switch {
		case strings.Contains(err.Error(), "port"):
			opts.PortInvalid = true
		case strings.Contains(err.Error(), "service"):
			opts.ServiceInvalid = true
		default:
			fmt.Fprintf(os.Stderr, "忽略无法识别的启动参数: %v\n", err)
		}
		return opts
	}
	return applyToOptions(fs)
}

// applyToOptions 把 FlagSet 解析结果转换为 app.Options。
//
// 各可选值选项的取值语义与旧解析器逐条对齐：
//   - version：值 =true/1/on 等布尔字面量（经 app.EnvBoolValue）或留空为开，
//     其余取值（如 v5.4.0）视为「检查更新的版本号」而非开关；
//   - se/sr：=URL 兼作站点地址前缀，=on 等布尔写法视为裸标志；
//   - rp/rsc：同上，=on 视为「不带值」（随机密码 / 清除安全码）。
func applyToOptions(fs *flag.FlagSet) app.Options {
	var opts app.Options
	opts.Config = strings.TrimSpace(strFlag(fs, "config"))
	opts.Help = boolFlag(fs, "help")
	if fs.Changed("version") {
		value := strings.TrimSpace(strFlag(fs, "version"))
		opts.Version = strings.Compare(value, "") == 0 || app.EnvBoolValue(value)
	}
	if fs.Changed("se") {
		opts.Entry = true
		if v := strings.TrimSpace(strFlag(fs, "se")); strings.Compare(v, "") != 0 && !app.EnvBoolValue(v) {
			opts.BaseURL = v
		}
	}
	if fs.Changed("sr") {
		opts.Reset = true
		if v := strings.TrimSpace(strFlag(fs, "sr")); strings.Compare(v, "") != 0 && !app.EnvBoolValue(v) {
			opts.BaseURL = v
		}
	}
	if fs.Changed("sd") {
		opts.DisableEntry = true
	}
	if fs.Changed("rp") {
		opts.ResetPW = true
		if v := strings.TrimSpace(strFlag(fs, "rp")); strings.Compare(v, "") != 0 && !app.EnvBoolValue(v) {
			opts.ResetPWValue = v
		}
	}
	if fs.Changed("rsc") {
		opts.ResetCode = true
		if v := strings.TrimSpace(strFlag(fs, "rsc")); strings.Compare(v, "") != 0 && !app.EnvBoolValue(v) {
			opts.ResetCodeValue = v
		}
	}
	if fs.Changed("upgrade") {
		opts.UpgradeSet = true
		opts.Upgrade = strings.TrimSpace(strFlag(fs, "upgrade"))
		if strings.Compare(opts.Upgrade, "true") == 0 {
			// NoOptDefVal 哨兵：裸写 -upgrade 与旧解析器一致取空串
			//（upgrade.go 中空串与 "true" 同为默认动作「检查并下载」，语义等价）
			opts.Upgrade = ""
		}
	}
	opts.Install = boolFlag(fs, "install")
	opts.Uninstall = boolFlag(fs, "uninstall")
	if fs.Changed("service") {
		opts.ServiceAct = strings.TrimSpace(strFlag(fs, "service"))
		if strings.Compare(opts.ServiceAct, "") == 0 {
			// --service=（空动作名）与「缺参」同罪：不能退化成启动服务
			opts.ServiceInvalid = true
		}
	}
	opts.NodeJoin = strings.TrimSpace(strFlag(fs, "node-join"))
	opts.NodeJoinAddress = strings.TrimSpace(strFlag(fs, "node-address"))
	if strings.Compare(opts.NodeJoin, "") == 0 && fs.Changed("node-join") {
		opts.NodeJoinInvalid = true
	}
	if strings.Compare(opts.NodeJoinAddress, "") == 0 && fs.Changed("node-address") {
		opts.NodeJoinInvalid = true
	}
	if fs.Changed("port") {
		opts.Port = intFlag(fs, "port")
		opts.PortSet = true
		if opts.Port < 1 || opts.Port > 65535 {
			opts.PortInvalid = true
		}
	}
	return opts
}

// strFlag / boolFlag / intFlag FlagSet 取值的小包装（省略重复的错误忽略）。
func strFlag(fs *flag.FlagSet, name string) string {
	value, _ := fs.GetString(name)
	return value
}

func boolFlag(fs *flag.FlagSet, name string) bool {
	value, _ := fs.GetBool(name)
	return value
}

func intFlag(fs *flag.FlagSet, name string) int {
	value, _ := fs.GetInt(name)
	return value
}
