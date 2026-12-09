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
//
// 未显式指定站点地址时，绝对地址按本机所有网卡 IP 逐条打印（internal/netaddr）：
// 主机名在很多机器上并不解析（容器、没配 hosts 的云主机），只给一条
// `http://<主机名>:<端口>` 等于给了一个点不开的地址，用户还得自己去查 IP。
// 显式站点地址（域名 / 反代）只打印该地址，网卡 IP 与回环在该场景下端到端都不通。
package app

import (
	"fmt"
	"io"
	"os"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/netaddr"
	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 安全入口相关的环境变量
const (
	envEntry        = "GOPANEL_ENTRY"
	envEntryReset   = "GOPANEL_ENTRY_RESET"
	envEntryDisable = "GOPANEL_ENTRY_DISABLE"
	envBaseURL      = "GOPANEL_BASE_URL"
)

// entryOptions 入口查询/重置的最终生效选项。
type entryOptions struct {
	show    bool   // 打印入口 URL
	reset   bool   // 重置随机入口路径
	disable bool   // 关闭安全入口
	base    string // 站点地址前缀（scheme://host[:port]，可由 -se=URL 传入）
}

// entryOptionsOf 合并命令行与环境变量来源（命令行优先，环境变量兜底）。
func entryOptionsOf(cli Options, env entryOptions) entryOptions {
	base := cli.BaseURL
	if strings.Compare(base, "") == 0 {
		base = env.base
	}
	return entryOptions{
		show:    cli.Entry || env.show,
		reset:   cli.Reset || env.reset,
		disable: cli.DisableEntry || env.disable,
		base:    base,
	}
}

// entryFromEnv 读取入口查询/重置的环境变量入口。
func entryFromEnv() entryOptions {
	return entryOptions{
		show:    envBool(envEntry),
		reset:   envBool(envEntryReset),
		disable: envBool(envEntryDisable),
		base:    strings.TrimSpace(os.Getenv(envBaseURL)),
	}
}

// entryRequested 是否请求了入口查询/重置（命令行或环境变量任一命中）。
func entryRequested(opts entryOptions) bool {
	return opts.show || opts.reset || opts.disable
}

// runEntryCommand 读取配置后执行入口查询/重置（命令行入口，不初始化日志与服务）。
// 配置读取失败时仍以 0 退出：这是排障命令，非零码会被调用方误判为进程异常。
func runEntryCommand(confFile string, opts entryOptions) int {
	cfg, err := config.Load(confFile)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法读取配置（%s）：%v\n", confFile, err)
		_, _ = fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml 的 db 段（db.type 可选 sqlite / mysql / mariadb / postgres，默认 sqlite）")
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
	baseURLs := resolveBaseURLs(cfg, opts.base)

	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法读取安全入口：数据库连接失败（%v）\n", err)
		_, _ = fmt.Fprintf(os.Stdout, "数据库摘要: %s\n", cfg.DB.Summary())
		_, _ = fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_DB_* / DB_* 环境变量或 /etc/gopanel/config.toml 的 db 段后重试")
		return 0
	}
	// 命令式工具用完即关：同一进程内多次调用（测试 / 多次排障）不泄漏连接，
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
	if opts.disable {
		if _, derr := safesvc.SafeEntry.SetEnabled(false); derr != nil {
			_, _ = fmt.Fprintf(os.Stdout, "关闭安全入口失败：%v\n", derr)
			return 0
		}
		_, _ = fmt.Fprintln(os.Stdout, "安全入口已关闭：登录页恢复常规地址，直接访问端口根路径即可进入")
		// 运行中的面板会按 TTL 回读 KV（见 safeentry.safeEntryCacheTTL），
		// 这里明确告知无需重启，避免用户误以为要手动重启服务才生效。
		_, _ = fmt.Fprintln(os.Stdout, "提示: 变更已实时生效（运行中的面板会在 1 秒内自动读取新配置，无需重启服务）")
		for _, base := range baseURLs {
			_, _ = fmt.Fprintf(os.Stdout, "登录地址: %s/login\n", base)
		}
		return 0
	}
	info, err := safeEntryForCLI(opts.reset)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法读取安全入口：%v\n", err)
		return 0
	}
	printEntry(os.Stdout, info, baseURLs)
	return 0
}

// safeEntryForCLI 读取（或重置）安全入口信息。
func safeEntryForCLI(reset bool) (safesvc.SafeEntryInfo, error) {
	if reset {
		return safesvc.SafeEntry.Generate()
	}
	return safesvc.SafeEntry.Info(), nil
}

// resolveBaseURLs 返回打印地址使用的前缀列表（顺序即打印顺序）。
//
// 显式传入（-se=URL / GOPANEL_BASE_URL）时只有一条：域名 / 反代部署下网卡 IP
// 拼出来的地址端到端都不通，多列只会误导。未显式传入时按网卡逐个来一条，
// 再补上主机名与端口推断的地址——主机名可解析的环境（本机 mDNS / 内网 DNS）
// 用它比记 IP 方便，可解析性由调用方按地址是否已在列表中判断。
//
// 协议头跟随 [server] tls_enable（与安装完成提示 accessurl.go 同口径）：
// 面板端口直出 HTTPS 时打印成 http:// 等于给了一条点不进去的地址。
func resolveBaseURLs(cfg *config.Config, explicit string) []string {
	if strings.Compare(explicit, "") != 0 {
		return []string{withScheme(explicit)}
	}
	port := config.DefaultPort
	if cfg != nil && cfg.Server.Port > 0 {
		port = cfg.Server.Port
	}
	https := cfg != nil && cfg.Server.TLSEnable
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, ip := range netaddr.Hosts() {
		base := netaddr.FormatProto(https, ip, port)
		seen[base] = true
		out = append(out, base)
	}
	named := netaddr.HostBaseURLProto(hostnameOrLoopback(), port, https)
	if !seen[named] {
		out = append(out, named)
	}
	return out
}

// withScheme 缺少协议前缀时补 http://（用户常直接传 example.com 或 host:port）。
func withScheme(value string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(value), "/")
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	return "http://" + trimmed
}

// hostnameOrLoopback 本机主机名（不可用时回退 127.0.0.1）
func hostnameOrLoopback() string {
	if name, err := os.Hostname(); err == nil && strings.Compare(strings.TrimSpace(name), "") != 0 {
		return strings.TrimSpace(name)
	}
	return "127.0.0.1"
}

// printEntry 打印安全入口信息。
//
// baseURLs 是站点前缀列表（[0] 为「主地址」，其余是同一台机器的其它入口）：
// 每条都拼成完整登录地址直接可点——未启用时是 `<前缀>/login`，启用后由
// printEntryEnabled 补上随机路径（见该函数的说明）。
func printEntry(out io.Writer, info safesvc.SafeEntryInfo, baseURLs []string) {
	if len(baseURLs) == 0 {
		baseURLs = []string{netaddr.HostBaseURL("", config.DefaultPort)}
	}
	if !info.Enabled || strings.Compare(info.Path, "") == 0 {
		_, _ = fmt.Fprintln(out, "安全入口未启用：登录页为常规地址，直接访问端口根路径即可")
		for _, base := range baseURLs {
			_, _ = fmt.Fprintf(out, "登录地址: %s/login\n", base)
		}
		return
	}
	_, _ = fmt.Fprintln(out, "安全入口已启用，当前访问入口如下：")
	printEntryEnabled(out, info, baseURLs)
}

// printEntryEnabled 打印「已启用」状态的地址段。
//
// 每条入口都给**完整**登录地址（`<前缀>/#/<随机路径>/login`），不再只给主地址一条
// 完整、其余只给前缀：多网卡机器上真正能用的往往不是第一条（云主机公网弹性 IP
// 常在最后），只给前缀等于把「拼路径」这件机械活丢回给用户，而随机路径本来就得
// 复制粘贴——多印几遍的成本远低于让用户自己看哪一条能通。
func printEntryEnabled(out io.Writer, info safesvc.SafeEntryInfo, baseURLs []string) {
	_, _ = fmt.Fprintf(out, "登录地址: %s/#%s\n", baseURLs[0], info.LoginURL)
	if len(baseURLs) > 1 {
		_, _ = fmt.Fprintln(out, "其它入口:")
		for _, base := range baseURLs[1:] {
			_, _ = fmt.Fprintf(out, "  %s/#%s\n", base, info.LoginURL)
		}
	}
	_, _ = fmt.Fprintf(out, "相对路径: #%s\n", info.LoginURL)
	_, _ = fmt.Fprintf(out, "入口基路径: /%s\n", info.Path)
	_, _ = fmt.Fprintf(out, "提示: 域名 / 反向代理部署请以「相对路径」拼站地址（如 https://panel.example.com/#%s）\n", info.LoginURL)
}
