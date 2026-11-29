// cli_flags.go 启动参数的 pflag 实现：历史写法归一 + FlagSet 定义。
//
// 位置约定：与 cli.go / usage.go 同属根包（package main）解析层——传参是入口
// main.go 的职责，internal/app 只接收解析结果。
//
// 从解析主流程拆出的原因：pflag 不认单横线长选项（-config 会被拆成 shorthand 簇）、
// 不识别裸词子命令、可选值选项需要 NoOptDefVal 模拟——这些兼容层与「解析结果」
// 是两个主题，分文件各自保持短小。
//
// 归一链路：normalizeArgs 把历史写法（单横线长选项 / 裸词子命令 / 裸标志）统一
// 转成 pflag 可解析的规范形式，再交给 FlagSet.Parse；行为契约与手写解析器一致：
//   - 裸词子命令（install / status / restart …）与 -键名 形式等价；
//   - 可选值选项（-se[=URL] / -rp[=<值>] / -upgrade[=<动作>] …）裸写取 NoOptDefVal，
//     不吞下一个参数；
//   - 空格传值仅 -service（历史契约）与 -p（新增能力）支持，其余（-c config.toml
//     等遗留写法）一律忽略，未知参数不会打断启动；
//   - 未知 flag 容忍（仅提示），拼错的裸词子命令明确报错。
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	flag "github.com/spf13/pflag"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// looksLikeCommand 判断一个无横线裸词是否「像一条命令 / 选项名」：
// 只含字母与内部横线（uninstall、reset-entry）。
// 含数字、点、斜杠、等号的一律按历史遗留值看待（12395、0.0.0.0、/opt/gopanel），
// 静默忽略即可——脚本透传的遗留值很常见，不该为它们刷告警。
// （与解析层同源：internal/app 里的启动编排不感知裸词判定，故此处持有。）
func looksLikeCommand(token string) bool {
	if token == "" || strings.HasPrefix(token, "-") {
		return false
	}
	for _, r := range token {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-':
		default:
			return false
		}
	}
	return true
}

// flagAliases 历史写法 → 规范 flag 名（pflag 只定义规范名，别名在此归一）。
// 覆盖旧解析器「= 传值」分支与裸标志分支的全部键名。
var flagAliases = map[string]string{
	`c`:                   `config`,
	`config`:              `config`,
	`v`:                   `version`,
	`version`:             `version`,
	`h`:                   `help`,
	`help`:                `help`,
	`se`:                  `se`,
	`entry`:               `se`,
	`sr`:                  `sr`,
	`reset-entry`:         `sr`,
	`sd`:                  `sd`,
	`disable-entry`:       `sd`,
	`rp`:                  `rp`,
	`reset-password`:      `rp`,
	`rsc`:                 `rsc`,
	`reset-security-code`: `rsc`,
	`upgrade`:             `upgrade`,
	`update`:              `upgrade`,
	`install`:             `install`,
	`uninstall`:           `uninstall`,
	`service`:             `service`,
	`node-join`:           `node-join`,
	`node-address`:        `node-address`,
	`p`:                   `port`,
	`port`:                `port`,
}

// bareCommands 裸词子命令 → 归一后的 flag 形式（与 -键名 等价）。
//
// 存在的意义：运维习惯写子命令风格（`gopanel uninstall`、`gopanel status`）；
// pflag 原生把非 flag token 当位置参数，必须在归一层映射成 flag。
// `service` 映射为裸 --service（动作名取下一个参数，缺参时 pflag 报错
// → serviceInvalid），status / start / stop / restart 直接内联为动作值。
var bareCommands = map[string]string{
	`help`:                `--help`,
	`version`:             `--version`,
	`upgrade`:             `--upgrade`,
	`install`:             `--install`,
	`uninstall`:           `--uninstall`,
	`se`:                  `--se`,
	`entry`:               `--se`,
	`sr`:                  `--sr`,
	`reset-entry`:         `--sr`,
	`sd`:                  `--sd`,
	`disable-entry`:       `--sd`,
	`rp`:                  `--rp`,
	`reset-password`:      `--rp`,
	`rsc`:                 `--rsc`,
	`reset-security-code`: `--rsc`,
	`service`:             `--service`,
	`status`:              `--service=status`,
	`start`:               `--service=start`,
	`stop`:                `--service=stop`,
	`restart`:             `--service=restart`,
}

// unknownCommandHint 未知裸词的提示文案（与旧解析器保持同一份措辞）。
const unknownCommandHint = `（提示: 子命令支持 install / uninstall / status / start / stop / restart / version / upgrade / help；带值选项请用 -key=value）`

// normalizeArgs 把命令行参数归一为 pflag 可解析的形式，返回归一后的切片。
//
// 逐 token 处理（nextIsValue 跟踪「空格传值 flag 的下一个参数是值」）：
//   - 裸词：查 bareCommands 映射；未命中的裸词若「看起来像命令」必须提示——
//     静默丢弃会让拼错的 `unintall` 退化成按默认方式启动服务，退出码仍是 0；
//   - 带横线：去前缀后按 name(=value) 解析，别名归一为规范名再决定去向。
func normalizeArgs(args []string) []string {
	out := make([]string, 0, len(args))
	nextIsValue := false
	for _, raw := range args {
		token := strings.TrimSpace(raw)
		if token == "" {
			continue
		}
		if nextIsValue {
			// 上一个 token 是空格传值 flag（--service / --port），这是它的值：
			// 原样透传，不得再按裸词子命令映射
			out = append(out, token)
			nextIsValue = false
			continue
		}
		if !strings.HasPrefix(token, "-") {
			mapped, ok := bareCommands[token]
			if !ok {
				if looksLikeCommand(token) {
					fmt.Fprintf(os.Stderr, "无法识别的命令或参数: %s%s\n", token, unknownCommandHint)
				}
				// 含数字 / 点 / 斜杠的裸词按历史遗留值处理（12395、0.0.0.0、目录路径），静默忽略
				continue
			}
			out = append(out, mapped)
			if mapped == "--service" {
				nextIsValue = true // 动作名取下一个参数
			}
			continue
		}
		var consumesNext bool
		out, consumesNext = appendNormalizedFlag(out, token)
		nextIsValue = consumesNext
	}
	return out
}

// appendNormalizedFlag 归一单个带横线 token（-x / --x / -x=v / --x=v）。
// 第二个返回值表示该 flag 是否以空格形式取下一个参数（service / port）。
func appendNormalizedFlag(out []string, token string) ([]string, bool) {
	body := strings.TrimPrefix(strings.TrimPrefix(token, "-"), "-")
	name, value, hasValue := strings.Cut(body, "=")
	canon, known := flagAliases[name]
	if !known {
		if hasValue {
			// 未知 flag 带值：仅提示不终止（参数解析发生在日志初始化之前，直接写 stderr）
			fmt.Fprintf(os.Stderr, "忽略无法识别的启动参数: %s\n", token)
		}
		// 未知 flag 不带值：按历史遗留值静默忽略，避免启动被无谓告警刷屏
		return out, false
	}
	if hasValue {
		return append(out, "--"+canon+"="+value), false
	}
	switch canon {
	case "service":
		// 动作名取下一个参数（status / start / …）；末尾缺参时 pflag 报
		// "flag needs an argument" → parseArgs 标记 serviceInvalid
		return append(out, "--service"), true
	case "port":
		// 新能力：-p 8080 空格写法（端口值取下一个参数）
		return append(out, "--port"), true
	case "config":
		// 历史契约：空格写法一律忽略（-c config.toml 不生效；必须 -c=...）。
		// 直接丢弃 token，避免 pflag 把下一个参数当成路径吞掉
		return out, false
	case "node-join", "node-address":
		// 地址含冒号与斜杠，只能 `=` 传值：裸写置空值，由 postprocess 标记
		// nodeJoinInvalid（用法错误），不能静默——否则「接入」会假成功
		return append(out, "--"+canon+"="), false
	default:
		// 可选值 / 布尔 flag：裸写即生效（NoOptDefVal 提供缺省值，不吞下一参数）
		return append(out, "--"+canon), false
	}
}

// newFlagSet 构造主程序 FlagSet：只定义规范名（别名已在 normalizeArgs 归一）。
//
// 帮助文本即由本定义自动生成（fs.PrintDefaults）：每个 flag 的 usage 说明
// 就是「唯一事实来源」，改行为时同步改这里的说明即可，不再维护手写文档。
func newFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("gopanel", flag.ContinueOnError)
	// 容错原则：未知 flag 不阻断启动（与旧解析器的容忍行为一致）
	fs.ParseErrorsAllowlist.UnknownFlags = true
	// pflag 自带的报错与用法输出由本包统一接管（帮助输出见 main.go printUsage）
	fs.SetOutput(io.Discard)

	// shorthand 仅登记 -c / -p / -v / -h 四个单字符写法，让自动生成的用法
	// 列表能看到短写法；多字符单横线（-config / -install / -se 等）由
	// normalizeArgs 归一为双横线长名，pflag 无需感知
	fs.StringP("config", "c", "", "配置文件路径；等价环境变量 GOPANEL_CONFIG（默认 /etc/gopanel/config.toml）")
	fs.IntP("port", "p", envPortDefault(), "面板监听端口；默认取环境变量 GOPANEL_PORT，否则内置默认值；显式传参覆盖环境变量（临时调试，持久化请改配置文件或安装脚本 -p/--port）")
	fs.StringP("version", "v", "", "输出版本（=true/1/on 等布尔写法；其余取值视为检查更新的版本号而非开关）")
	fs.BoolP("help", "h", false, "显示本帮助")
	fs.String("se", "", "打印当前安全访问入口 URL；=URL 兼作站点地址前缀（域名 / 反代部署），=on 等布尔写法视为裸标志")
	fs.String("sr", "", "重置安全入口随机路径并打印新入口；=URL 兼作站点地址前缀")
	fs.String("sd", "", "关闭安全入口（登录页恢复常规地址，忘记入口时的兜底出口；实时生效，无需重启服务）")
	fs.String("rp", "", "重置后台密码：不带值随机重置并打印；=<新密码> 或 =<用户名>:<新密码>（8-64 位，两类字符）")
	fs.String("rsc", "", "重置宿主机终端安全码：不带值清除（回落 IP 白名单）；=<新安全码> 直接覆盖（4-64 位）")
	fs.String("upgrade", "", "检查更新并下载（缺省动作）；=check 只检查；=cancel 取消待生效包；=force 强制重装当前通道最新发布")
	fs.Bool("install", false, "注册 systemd 服务（gopanel.service）并启动：写 unit + daemon-reload + enable（开机自启）+ start（需要 Linux root + systemd）")
	fs.Bool("uninstall", false, "卸载 systemd 服务：停止 + 禁用 + 删除 unit（不删除程序与数据）")
	fs.String("service", "", "服务操作：status / start / stop / restart（支持空格传值：-service status）")
	fs.String("node-join", "", "把本机注册为某主节点的子节点：<主节点访问地址>（在子节点上执行；令牌从主节点「主机节点」页的注册命令获取）")
	fs.String("node-address", "", "节点接入可选：主节点访问本机面板的地址（缺省按站点地址与出口 IP 自动推断）")

	// 可选值 flag：裸写取 NoOptDefVal（非空才能避免 pflag 吞下一个参数），
	// `=` 带值时取等号值。取 "true" 的语义与旧解析器一致：
	// se/sr → 裸标志；rp/rsc → 布尔字面量走 EnvBoolValue 落回「不带值」；
	// upgrade/version → "true" 分别映射默认升级动作 / 版本开关。
	// 经 VisitAll 回填（flag 实例必非 nil），不做 Lookup 后解引用
	optionalNoOpt := map[string]string{
		"se": "true", "sr": "true", "sd": "true",
		"rp": "true", "rsc": "true", "upgrade": "true", "version": "true",
	}
	fs.VisitAll(func(f *flag.Flag) {
		if noOpt, ok := optionalNoOpt[f.Name]; ok {
			f.NoOptDefVal = noOpt
		}
	})
	return fs
}

// envPortDefault 端口 flag 的默认值：环境变量 GOPANEL_PORT / GOPANEL_SERVER_PORT
// 合法（1-65535）时取之——「环境变量作为 flag 默认值」：未显式传参时生效，
// 显式传 -p/--port 则覆盖（临时调试）。非法值告警并回落内置默认端口，
// 不阻断启动（配置层 viper 接线读到同一变量时会再按配置层校验）。
func envPortDefault() int {
	for _, key := range []string{config.EnvPort, config.EnvServerPort} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		port, err := strconv.Atoi(value)
		if err == nil && port >= 1 && port <= 65535 {
			return port
		}
		fmt.Fprintf(os.Stderr, "警告: 环境变量 %s=%q 不是合法端口（1-65535），忽略\n", key, value)
	}
	return config.DefaultPort
}
