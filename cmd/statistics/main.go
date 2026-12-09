// GoPanel 统计端独立入口（公共统计页 + /api/statistics/*）。
//
// 构建：go build -o GoPanel-statistics ./cmd/statistics
//
// 职责边界：传参解析在本文件（与面板根 main.go 对称：入口 = 传参 + 调用
// 内部包启动编排），internal/statisticsapp 只做启动编排、接收 Options。
//
// 传参用 spf13/pflag，与面板同一套容错约定：`=` 传值（-c 另支持空格写法）、
// 未知参数容忍（仅提示不退出，容器场景）、帮助文本由 flag 定义自动生成
// （fs.PrintDefaults，说明写在 newFlagSet 定义处，避免手写文档漂移）。
//
// 与面板入口完全分开：本入口只装配统计站需要的部分（统计前端产物 +
// 数据库 + 统计接口），不加载管理端路由、不注册管理员账号，也不经过
// 面板的命令行子命令 / 访问管控 / 任务中心。
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	flag "github.com/spf13/pflag"

	statsassets "cnb.cool/liumou178/GoPanel/frontend/statistics"
	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/statisticsapp"
)

// usageHeader / printUsage 帮助输出：选项列表由 pflag 按 flag 定义自动生成
// （fs.PrintDefaults，usage 说明写在 newFlagSet 定义处，是唯一事实来源），
// 只保留一行标题与配置键提示，避免手写文档与实现漂移。
const usageHeader = `GoPanel 统计端（公共统计页 + /api/statistics/*）

用法:
  GoPanel-statistics [选项]

数据库与监听端口来自与面板相同的配置键：[db] / [statistics] 段
（环境变量 GOPANEL_* 同名生效，如 GOPANEL_STATISTICS_PORT）。

选项:
`

func printUsage(fs *flag.FlagSet) {
	// 解析时输出被导向 io.Discard（报错由 parseArgs 统一接管），
	// 帮助输出前临时切回 stdout
	fs.SetOutput(os.Stdout)
	_, _ = fmt.Fprint(os.Stdout, usageHeader)
	fs.PrintDefaults()
}

// parseArgs 解析统计端入口参数：未知参数容忍（仅提示，不阻断启动）。
func parseArgs(fs *flag.FlagSet, args []string) statisticsapp.Options {
	var opts statisticsapp.Options
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		// 容忍继续：已解析的部分保留（UnknownFlags 白名单覆盖未知 flag，
		// 剩余错误只有「值非法」一类，按缺省值继续）
		fmt.Fprintf(os.Stderr, "忽略无法识别的启动参数: %v\n", err)
	}
	configPath, _ := fs.GetString("config")
	opts.ConfigPath = strings.TrimSpace(configPath)
	return opts
}

// newFlagSet 构造统计端 FlagSet。帮助文本由本定义自动生成，
// 每个 flag 的 usage 说明是「唯一事实来源」。
func newFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("gopanel-statistics", flag.ContinueOnError)
	// 容器场景第一原则：未知 flag 不阻断启动（与面板入口的容忍行为一致）
	fs.ParseErrorsAllowlist.UnknownFlags = true
	// pflag 自带的报错与用法输出由本包统一接管（帮助输出见 printUsage）
	fs.SetOutput(io.Discard)

	fs.StringP("config", "c", "", "配置文件路径；等价环境变量 GOPANEL_CONFIG（默认 /etc/gopanel/config.toml，缺失时完全由环境变量驱动）")
	fs.Bool("version", false, "输出版本；等价环境变量 GOPANEL_VERSION=1")
	fs.BoolP("help", "h", false, "显示本帮助")
	return fs
}

// normalizeArgs 把单横线长选项（-config / -version / -help，历史文档写法）
// 归一为双横线：pflag 会把单横线长选项拆成 shorthand 簇（-config → -c + 值
// "onfig"），必须归一。统计端无裸词子命令，无需面板那套归一层。
func normalizeArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, raw := range args {
		token := strings.TrimSpace(raw)
		if strings.HasPrefix(token, "-") && !strings.HasPrefix(token, "--") && strings.Compare(token, "-") != 0 {
			name, _, _ := strings.Cut(strings.TrimPrefix(token, "-"), "=")
			switch name {
			case "config", "version", "help":
				token = "-" + token
			}
		}
		out = append(out, token)
	}
	return out
}

// envTruthy 解析布尔型环境变量（1/true/yes/on 为真，其它为假）。
func envTruthy(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

func main() {
	fs := newFlagSet()
	opts := parseArgs(fs, os.Args[1:])
	if help, _ := fs.GetBool("help"); help {
		printUsage(fs)
		return
	}
	if version, _ := fs.GetBool("version"); version || envTruthy(config.EnvVersion) {
		bootstrap.Apply()
		_, _ = fmt.Fprintln(os.Stdout, bootstrap.Version())
		return
	}

	statisticsapp.SetAssets(statsassets.Assets())
	statisticsapp.Run(opts)
}
