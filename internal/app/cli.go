// cli.go 启动参数与配置文件路径解析。
//
// 独立成文件的原因：这些函数是「容器里配置不生效」类问题的第一现场——
// 环境变量与命令行的优先级、未知参数的忽略规则都在这里，
// 与 run() 的启动编排分开便于单测覆盖（见 main_test.go）。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou.site/GoPanel/internal/config"
)

// cliOptions 命令行解析结果。
type cliOptions struct {
	config       string // 配置文件路径（-c / -config）
	version      bool   // 输出版本
	help         bool   // 显示帮助
	entry        bool   // 打印安全访问入口 URL（-se）
	reset        bool   // 重置安全入口随机路径（-sr）
	baseURL      string // 站点地址前缀（-se=URL / -sr=URL）
	resetPW      bool   // 重置后台密码（-rp）
	resetPWValue string // -rp=<新密码> 或 -rp=<用户名>:<新密码>（空=随机生成）
	install      bool   // 注册 systemd 服务并启动（-install，基于 glsm）
	uninstall    bool   // 卸载 systemd 服务（-uninstall）
	serviceAct   string // 服务操作 status/start/stop/restart（-service <action>）
	// serviceInvalid -service 缺少操作名：必须报错退出，
	// 静默忽略会让本命令退化成「启动服务」（默认行为），与调用方预期完全相反
	serviceInvalid bool
	upgrade        string // 更新检查 / 升级（-upgrade[=check|cancel]，见 upgrade.go）
	upgradeSet     bool   // 是否显式出现 -upgrade（区分「未用」与「裸 -upgrade」）
}

// bareSubcommands 裸词子命令 → 与 -xxx 形式等价的解析动作。
//
// 存在的意义：运维习惯写子命令风格（`gopanel uninstall`、`gopanel status`），
// 而历史实现只认带横线的写法。裸词没有 `=`，会落进 key=value 解析的
// 「未找到等号」分支被静默忽略——命令等于没执行，进程继续走完整启动流程
// （连库 + 迁移 + 监听端口），最终报出与「卸载」毫无关系的
// `bind: address already in use`，排障方向被完全带偏。
//
// 只收录「本身就是完整动词」的单词；`help` 在 parseArgs 的 switch 里单列。
var bareSubcommands = map[string]func(*cliOptions){
	`version`:        func(o *cliOptions) { o.version = true },
	`upgrade`:        func(o *cliOptions) { o.upgradeSet = true },
	`se`:             func(o *cliOptions) { o.entry = true },
	`entry`:          func(o *cliOptions) { o.entry = true },
	`sr`:             func(o *cliOptions) { o.reset = true },
	`reset-entry`:    func(o *cliOptions) { o.reset = true },
	`rp`:             func(o *cliOptions) { o.resetPW = true },
	`reset-password`: func(o *cliOptions) { o.resetPW = true },
	`install`:        func(o *cliOptions) { o.install = true },
	`uninstall`:      func(o *cliOptions) { o.uninstall = true },
	`status`:         func(o *cliOptions) { o.serviceAct = `status` },
	`start`:          func(o *cliOptions) { o.serviceAct = `start` },
	`stop`:           func(o *cliOptions) { o.serviceAct = `stop` },
	`restart`:        func(o *cliOptions) { o.serviceAct = `restart` },
}

// parseArgs 解析命令行参数：接受 -c / -config / -version / -se / -sr / -rp /
// -install / -uninstall / -service / -upgrade / -h / --help / help，
// 同时接受等价的裸词子命令（uninstall / status / restart / version / upgrade 等，
// 见 bareSubcommands）；带值的选项值必须使用 `=` 传入
// （-service 与裸词 service 例外：取下一个参数作为操作名）；
// 其余参数（裸 -c config.yaml、-p 12395、webcore 遗留参数等）一律忽略，
// 避免未知 flag 让容器启动直接失败。
//
// 未知裸词（如拼错的 `unintall`）会明确提示而不是静默丢弃：
// 静默忽略会让「卸载」这类命令退化成启动服务，退出码仍是 0，
// 调用方无从察觉自己没有卸载。
func parseArgs(args []string) cliOptions {
	var opts cliOptions
	for i := 0; i < len(args); i++ {
		raw := strings.TrimSpace(args[i])
		if raw == "" {
			continue
		}
		switch raw {
		case "help", "-h", "--help", "-help":
			opts.help = true
			continue
		case "-version", "--version", "-v", "--v":
			opts.version = true
			continue
		case "-se", "--se":
			// 裸 -se：打印安全访问入口 URL
			opts.entry = true
			continue
		case "-sr", "--sr":
			// 裸 -sr：重置安全入口随机路径并打印新入口
			opts.reset = true
			continue
		case "-rp", "--rp":
			// 裸 -rp：管理员（创始人）密码重置为随机值并打印
			opts.resetPW = true
			continue
		case "-install", "--install":
			// 注册 systemd 服务（gopanel.service）并启动（仅 Linux root + systemd）
			opts.install = true
			continue
		case "-uninstall", "--uninstall":
			// 卸载 systemd 服务（停止 + 禁用 + 删除 unit）
			opts.uninstall = true
			continue
		case "-service", "--service", "service":
			// 服务操作：status|start|stop|restart（取下一个参数）
			// 缺参数时标记 serviceInvalid：不能默默继续启动流程
			if i+1 < len(args) {
				i++
				opts.serviceAct = strings.TrimSpace(args[i])
			}
			if opts.serviceAct == "" {
				opts.serviceInvalid = true
			}
			continue
		case "-upgrade", "--upgrade":
			// 裸 -upgrade：默认动作（检查并下载升级包）
			opts.upgradeSet = true
			continue
		}
		// 裸词子命令：与 -xxx 等价（uninstall / status / restart / version…）
		if apply, ok := bareSubcommands[raw]; ok {
			apply(&opts)
			continue
		}
		// 统一去掉前缀横线后按 key=value 解析
		name := strings.TrimPrefix(strings.TrimPrefix(raw, "-"), "-")
		key, value, found := strings.Cut(name, "=")
		if !found {
			// 空格分隔写法（裸 -c config.yaml / -p 12395 等）不参与解析。
			// 无横线的裸词若「看起来像命令」则必须提示：静默丢弃会让
			// `unintall`（拼错的 uninstall）退化成按默认方式启动服务，退出码仍是 0。
			// 含数字 / 点 / 斜杠的裸词按历史值处理（-p 12395、-host 0.0.0.0、
			// 目录路径等），只静默忽略，避免容器启动被无谓告警刷屏。
			if looksLikeCommand(raw) {
				fmt.Fprintf(os.Stderr, "无法识别的命令或参数: %s（提示: 子命令支持 install / uninstall / status / start / stop / restart / version / upgrade / help；带值选项请用 -key=value）\n", raw)
			}
			continue
		}
		switch key {
		case "c", "config":
			opts.config = strings.TrimSpace(value)
		case "se", "entry":
			// -se=URL 时 URL 兼作站点地址前缀，便于容器 / 反代场景打印可直接点击的地址
			opts.entry = true
			if v := strings.TrimSpace(value); v != "" && !envBoolValue(v) {
				opts.baseURL = v
			}
		case "sr", "reset-entry":
			opts.reset = true
			if v := strings.TrimSpace(value); v != "" && !envBoolValue(v) {
				opts.baseURL = v
			}
		case "rp", "reset-password":
			// -rp=<新密码> / -rp=<用户名>:<新密码>；=on 等布尔写法视为裸 -rp
			//（合法密码至少 8 位两类字符，不会与这些字面量冲突）
			opts.resetPW = true
			if v := strings.TrimSpace(value); v != "" && !envBoolValue(v) {
				opts.resetPWValue = v
			}
		case "upgrade", "update":
			// -upgrade[=check|cancel|off]：值可选，裸写法即默认动作
			opts.upgradeSet = true
			opts.upgrade = strings.TrimSpace(value)
		case "version", "v":
			opts.version = strings.TrimSpace(value) == "" || envBoolValue(value)
		default:
			// 未知参数忽略（仅提示，不终止启动）。
			// 参数解析发生在日志初始化之前，直接写 stderr，避免日志未就绪时丢失提示。
			fmt.Fprintf(os.Stderr, "忽略无法识别的启动参数: %s\n", raw)
		}
	}
	return opts
}

// resolveConfigFile 解析最终使用的配置文件路径：环境变量优先，其次命令行参数。
// GOPANEL_CONFIG 直接给出文件路径；
// 传目录（如 `-c config`）时自动补默认文件名，避免把目录当文件读取。
// 显式路径都未给出时按「存在性」选择缺省配置源：
// /etc/gopanel/config.toml 优先，安装目录 config/config.toml 回退
// （/etc 不可写的安装形态与开发态）；两者都不存在时仍指向
// /etc/gopanel/config.toml（安装脚本生成配置的目标位置）。
func resolveConfigFile(cliValue string) string {
	path := strings.TrimSpace(cliValue)

	if value := firstEnv(config.EnvConfigFile); value != "" {
		path = value
	}

	if path == "" {
		path = pickDefaultConfigFile(configExistsProbe)
	}
	if filepath.Ext(path) == "" {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, filepath.Base(config.DefaultConfigFile))
		}
	}
	return path
}

// configExistsProbe 缺省配置源探测（包级变量供单测注入，避免用例依赖真机文件系统）
var configExistsProbe = configFileExists

// pickDefaultConfigFile 在未显式指定配置时选择缺省配置源：
// /etc/gopanel/config.toml 存在 → 用它；安装目录相对路径存在 → 回退；
// 都不存在 → 指向 /etc/gopanel/config.toml（缺省目标位置）。
func pickDefaultConfigFile(exists func(string) bool) string {
	if exists(config.EtcConfigFile) {
		return config.EtcConfigFile
	}
	if exists(config.DefaultConfigFile) {
		return config.DefaultConfigFile
	}
	return config.EtcConfigFile
}

// configFileExists 判断路径是否存在且为普通文件（缺省配置源探测用）
func configFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// executableDirProbe 可执行文件真实所在目录探测（软链解析后，即安装目录；
// 包级变量供单测注入，避免用例依赖真机路径）
var executableDirProbe = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe)
}

// anchorSQLitePath 排障命令（-se / -sr / -rp）的 SQLite 相对路径重锚，使命令
// 在任意工作目录下都读写服务正在使用的同一个库。
//
// 配置里的 sqlite 路径是相对路径（install.sh 生成的 /etc/gopanel/config.toml
// 写 file = "data/gopanel.db"，语义相对**安装目录**——服务模式由 systemd 的
// WorkingDirectory 保证）。排障命令常在任意目录执行（如 cd /var/log/gopanel
// 后排查），相对路径会解析到错误位置，SQLite 报
// 「unable to open database file: out of memory (14)」（SQLITE_CANTOPEN）。
//
// 规则：绝对路径 / 当前目录下已存在 → 维持原样（开发态、已 cd 到安装目录）；
// 否则按「可执行文件真实所在目录」（软链解析后的安装目录）重锚，
// 避免向当前目录散落一个新的空库文件（会被误判为「数据丢了」）。
func anchorSQLitePath(cfg *config.Config) {
	if cfg == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(cfg.DB.Type)) {
	case "", "sqlite", "sqlite3":
	default:
		return
	}
	path := strings.TrimSpace(cfg.DB.Database)
	if path == "" || filepath.IsAbs(path) {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	dir := executableDirProbe()
	if dir == "" {
		return
	}
	cfg.DB.Database = filepath.Join(dir, path)
}

// looksLikeCommand 判断一个无横线裸词是否「像一条命令 / 选项名」：
// 只含字母与内部横线（uninstall、reset-entry）。
// 含数字、点、斜杠、等号的一律按历史遗留值看待（12395、0.0.0.0、/opt/gopanel），
// 静默忽略即可——容器里这类参数很常见，不该为它们刷告警。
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

// firstEnv 返回第一个非空环境变量的值。
func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

// envBool 判断环境变量是否为真值：1 / true / yes / on / y / t（不区分大小写）。
func envBool(key string) bool {
	return envBoolValue(os.Getenv(key))
}

// envBoolValue 解析真值字面量。
func envBoolValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on", "y", "t":
		return true
	}
	return false
}
