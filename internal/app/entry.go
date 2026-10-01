// entry.go 安全访问入口（安全入口）查询命令行。
//
// 用法：
//
//	GoPanel -se[=URL]      # 打印当前安全访问入口 URL（未启用时打印普通登录地址）
//	GoPanel -sr[=on]       # 重置随机入口路径，并打印重置后的 URL
//
// 存在意义：安全入口启用后登录页只能通过 `/<随机路径>/login` 访问，
// 引导页又刻意不显示随机路径（见 internal/handler/auth/entry.go），
// 因此「忘记入口」只能靠命令行从数据库取回——本文件就是这条出口。
//
// 环境变量优先：GOPANEL_ENTRY=1 等价 -se，GOPANEL_ENTRY_RESET=1 等价 -sr；
// GOPANEL_BASE_URL 可显式指定站点地址（域名 / 反代部署时填反代地址最准确）。
// 输出同时给出「主机名:端口」推断的绝对地址与相对路径，域名部署请以相对路径为准。
package app

import (
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	safesvc "cnb.cool/liumou.site/GoPanel/internal/service/safeentry"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// 安全入口相关的环境变量（bare 名为编排里直填的历史写法，一并兼容）
const (
	envEntry      = "GOPANEL_ENTRY"
	envEntryReset = "GOPANEL_ENTRY_RESET"
	envBaseURL    = "GOPANEL_BASE_URL"
	envHostBare   = "HOST"
	envPortBare   = "PORT"
)

// entryOptions 入口查询/重置的最终生效选项。
type entryOptions struct {
	show  bool   // 打印入口 URL
	reset bool   // 重置随机入口路径
	base  string // 站点地址前缀（scheme://host[:port]，可由 -se=URL 传入）
}

// entryOptionsOf 合并命令行与环境变量来源（命令行优先，环境变量兜底）。
func entryOptionsOf(cli cliOptions, env entryOptions) entryOptions {
	base := cli.baseURL
	if base == "" {
		base = env.base
	}
	return entryOptions{
		show:  cli.entry || env.show,
		reset: cli.reset || env.reset,
		base:  base,
	}
}

// entryFromEnv 读取入口查询/重置的环境变量入口。
func entryFromEnv() entryOptions {
	return entryOptions{
		show:  envBool(envEntry),
		reset: envBool(envEntryReset),
		base:  strings.TrimSpace(os.Getenv(envBaseURL)),
	}
}

// entryRequested 是否请求了入口查询/重置（命令行或环境变量任一命中）。
func entryRequested(opts entryOptions) bool {
	return opts.show || opts.reset
}

// runEntryCommand 读取配置后执行入口查询/重置（命令行入口，不初始化日志与服务）。
// 配置读取失败时仍以 0 退出：这是排障命令，非零码会被容器调用方误判为进程异常。
func runEntryCommand(confFile string, opts entryOptions) int {
	cfg, err := config.Load(confFile)
	if err != nil {
		fmt.Fprintf(os.Stdout, "无法读取配置（%s）：%v\n", confFile, err)
		fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml 的 db 段（db.type 可选 sqlite / mysql / mariadb / postgres，默认 sqlite）")
		return 0
	}
	// 相对 sqlite 路径按安装目录重锚：任意 cwd 执行都能读到服务的同一个库
	anchorSQLitePath(cfg)
	return runEntry(cfg, opts)
}

// runEntry 执行入口查询/重置并返回退出码。
//
// 数据库不可用（未初始化 / 连接失败）时不返回非零码，仅打印提示：
// 排障命令不应让 `docker exec` 的调用方把结果误判为进程崩溃。
func runEntry(cfg *config.Config, opts entryOptions) int {
	baseURL := resolveBaseURL(cfg, opts.base)

	db, err := store.Open(cfg.DB)
	if err != nil {
		fmt.Fprintf(os.Stdout, "无法读取安全入口：数据库连接失败（%v）\n", err)
		fmt.Fprintf(os.Stdout, "数据库摘要: %s\n", cfg.DB.Summary())
		fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_DB_* / DB_* 环境变量或 /etc/gopanel/config.toml 的 db 段后重试")
		return 0
	}
	// 命令式工具用完即关：同一进程内多次调用（测试 / 容器 exec）不泄漏连接，
	// 也避免 Windows 上 SQLite 文件句柄占用导致临时目录无法清理。
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	// 该路径只打印入口地址：屏蔽 GORM 默认控制台日志（KV 未写入时会有
	// `record not found` 噪声，干扰 `docker exec` 的肉眼读取）
	db.Logger = db.Logger.LogMode(gormlogger.Silent)
	store.SetDefault(db)
	// 刻意不调用 store.Migrate：读取入口只需 KV 表，
	// 未安装 / 未迁移的库直接按「未启用」输出即可，不必写库也不该刷屏迁移日志。
	info, err := safeEntryForCLI(opts.reset)
	if err != nil {
		fmt.Fprintf(os.Stdout, "无法读取安全入口：%v\n", err)
		return 0
	}
	printEntry(os.Stdout, info, baseURL)
	return 0
}

// safeEntryForCLI 读取（或重置）安全入口信息。
func safeEntryForCLI(reset bool) (safesvc.SafeEntryInfo, error) {
	if reset {
		return safesvc.SafeEntry.Generate()
	}
	return safesvc.SafeEntry.Info(), nil
}

// resolveBaseURL 决定打印地址使用的前缀。
// 优先显式传入（-se=URL / GOPANEL_BASE_URL），其次兼容编排直填的 HOST / PORT，
// 最后按主机名与监听端口推断；域名 / 反代部署请以相对路径自行拼接。
func resolveBaseURL(cfg *config.Config, explicit string) string {
	if explicit != "" {
		return withScheme(explicit)
	}
	if value := firstBareBaseEnv(); value != "" {
		return withScheme(value)
	}
	port := config.DefaultPort
	if cfg != nil && cfg.Server.Port > 0 {
		port = cfg.Server.Port
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(hostnameOrLoopback(), fmt.Sprintf("%d", port)))
}

// withScheme 缺少协议前缀时补 http://（用户常直接传 example.com 或 host:port）。
func withScheme(value string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(value), "/")
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	return "http://" + trimmed
}

// firstBareBaseEnv 兼容编排里直填的 HOST / PORT 变量（如 HOST=panel.example.com PORT=8080）。
func firstBareBaseEnv() string {
	host := strings.TrimSpace(os.Getenv(envHostBare))
	port := strings.TrimSpace(os.Getenv(envPortBare))
	switch {
	case host == "" && port == "":
		return ""
	case strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://"):
		return host
	case host == "":
		host = hostnameOrLoopback()
	case port == "":
		return host
	}
	return net.JoinHostPort(host, port)
}

// hostnameOrLoopback 本机主机名（不可用时回退 127.0.0.1）
func hostnameOrLoopback() string {
	if name, err := os.Hostname(); err == nil && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	return "127.0.0.1"
}

// printEntry 打印安全入口信息：
// 启用时给出完整登录地址 + 相对路径 + 入口基路径；未启用时给出普通登录地址。
func printEntry(out io.Writer, info safesvc.SafeEntryInfo, baseURL string) {
	if !info.Enabled || info.Path == "" {
		fmt.Fprintln(out, "安全入口未启用：登录页为常规地址，直接访问端口根路径即可")
		fmt.Fprintf(out, "登录地址: %s/login\n", baseURL)
		return
	}
	fmt.Fprintln(out, "安全入口已启用，当前访问入口如下：")
	fmt.Fprintf(out, "登录地址: %s/#%s\n", baseURL, info.LoginURL)
	fmt.Fprintf(out, "相对路径: #%s\n", info.LoginURL)
	fmt.Fprintf(out, "入口基路径: /%s\n", info.Path)
	fmt.Fprintf(out, "提示: 域名 / 反向代理部署请以「相对路径」拼站地址（如 https://panel.example.com/#%s）\n", info.LoginURL)
}
