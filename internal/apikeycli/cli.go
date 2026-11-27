// apikey_cli.go 命令行管理 API Key。
//
// 用法：
//
//	GoPanel apikey create                     # 默认名称 cli，白名单仅本机回环
//	GoPanel apikey create --name ci --whitelist 10.0.0.0/8
//	GoPanel apikey create --name ci --whitelist 10.1.2.3,10.1.2.4 --json
//	GoPanel apikey list                       # 列出全部 Key（含明文密钥）
//
// 存在意义：API Key 只能登录后台创建，纯命令行 / 自动化环境（CI、容器内
// 自测、curl 冒烟）没有会话态。持有服务器权限的操作者本来就能改库，
// 这里只是把同一套 service（白名单校验、禁用任意地址）搬到命令行。
//
// 与 -rp / -se 一样不初始化日志与服务，也不执行 store.Migrate：
// 未安装的库不被顺手建表；数据库连不上时给出明确提示。
package apikeycli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/pflag"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou178/GoPanel/internal/config"
	userrepo "cnb.cool/liumou178/GoPanel/internal/repository/user"
	apikeysvc "cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// CommandName 根命令名（main() 在常规参数解析前拦截）。
const CommandName = "apikey"

// defaultAPIKeyWhitelist 命令行默认白名单：仅本机回环，避免「一把 Key 打通全网」。
var defaultAPIKeyWhitelist = []string{"127.0.0.1/32", "::1/128"}

// Run 执行 apikey 子命令并返回进程退出码。
func Run(args []string) int {
	if len(args) == 0 {
		printAPIKeyHelp(os.Stderr)
		return 2
	}
	switch args[0] {
	case "create":
		return runAPIKeyCreate(args[1:])
	case "list", "ls":
		return runAPIKeyList(args[1:])
	case "help", "-h", "--help":
		printAPIKeyHelp(os.Stdout)
		return 0
	default:
		_, _ = fmt.Fprintf(os.Stderr, "未知子命令：apikey %s\n\n", args[0])
		printAPIKeyHelp(os.Stderr)
		return 2
	}
}

// printAPIKeyHelp 打印子命令帮助。
func printAPIKeyHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, `用法：GoPanel apikey <create|list> [选项]

  create  新建 API Key（默认自动开启 API Key 功能）
    --name <名称>          展示名，默认 cli
    --whitelist <列表>     IP / CIDR 白名单，逗号分隔；默认 127.0.0.1/32,::1/128
    --remark <备注>        备注，默认“命令行创建”
    --created-by <标识>    创建人用户名，默认取首个管理员
    --no-enable            不自动打开 API Key 总开关
    --json                 以 JSON 输出完整 Key
    --config <路径>        指定配置文件（等价 GOPANEL_CONFIG）

  list    列出全部 API Key（含明文密钥）
    --json                 以 JSON 输出
    --config <路径>        指定配置文件

示例：
  GoPanel apikey create --name ci --whitelist 10.0.0.0/8
  GoPanel apikey create --json | jq -r .key
  GoPanel apikey list
`)
}

// newAPIKeyFlagSet 公共 flag 集合（错误输出到 stderr，不打印 usage 噪声）。
func newAPIKeyFlagSet(name string) (*pflag.FlagSet, *string) {
	fs := pflag.NewFlagSet(name, pflag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	conf := fs.String("config", "", "配置文件路径（等价 GOPANEL_CONFIG）")
	return fs, conf
}

// runAPIKeyCreate 执行 create 子命令。
func runAPIKeyCreate(args []string) int {
	fs, confFlag := newAPIKeyFlagSet("apikey create")
	name := fs.String("name", "cli", "API Key 展示名")
	whitelist := fs.StringSlice("whitelist", defaultAPIKeyWhitelist, "IP / CIDR 白名单（逗号分隔，可重复）")
	remark := fs.String("remark", "命令行创建", "备注")
	createdBy := fs.String("created-by", "", "创建人（用户名；默认取首个管理员）")
	noEnable := fs.Bool("no-enable", false, "不自动开启 API Key 总开关")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "多余的参数：%s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	db, code := openAPIKeyDB(*confFlag, "创建")
	if db == nil {
		return code
	}
	defer closeAPIKeyDB(db)

	key, err := apikeysvc.Create(*name, *remark, *whitelist, resolveCreatedBy(*createdBy))
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "创建 API Key 失败：%v\n", err)
		if strings.Contains(err.Error(), "no such table") {
			_, _ = fmt.Fprintln(os.Stderr, "提示：面板尚未安装（KV 表不存在），请先完成安装向导")
		}
		return 1
	}
	enabledNote := ""
	if !*noEnable && !apikeysvc.Enabled() {
		if err := apikeysvc.SetEnabled(true); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "警告：Key 已创建，但自动开启 API Key 功能失败：%v\n", err)
			enabledNote = "（总开关仍关闭，请在系统设置中手动开启）"
		} else {
			enabledNote = "（已自动开启 API Key 功能）"
		}
	} else if !apikeysvc.Enabled() {
		enabledNote = "（总开关关闭，Key 暂不可用）"
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(key); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "输出 JSON 失败：%v\n", err)
			return 1
		}
		return 0
	}

	_, _ = fmt.Fprintf(os.Stdout, "API Key 已创建%s\n\n", enabledNote)
	_, _ = fmt.Fprintf(os.Stdout, "  名称：%s\n", key.Name)
	_, _ = fmt.Fprintf(os.Stdout, "  密钥：%s\n", key.Key)
	_, _ = fmt.Fprintf(os.Stdout, "  白名单：%s\n", strings.Join(key.Whitelist, ", "))
	if key.Remark != "" {
		_, _ = fmt.Fprintf(os.Stdout, "  备注：%s\n", key.Remark)
	}
	_, _ = fmt.Fprintf(os.Stdout, "\n调用示例（自签证书用 -k）：\n")
	_, _ = fmt.Fprintf(os.Stdout, "  curl -k -H \"%s: %s\" %s\n",
		apikeysvc.HeaderName, key.Key, apiBaseURL(*confFlag))
	return 0
}

// runAPIKeyList 执行 list 子命令。
func runAPIKeyList(args []string) int {
	fs, confFlag := newAPIKeyFlagSet("apikey list")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "多余的参数：%s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	db, code := openAPIKeyDB(*confFlag, "查询")
	if db == nil {
		return code
	}
	defer closeAPIKeyDB(db)

	keys := apikeysvc.List()
	if *asJSON {
		if keys == nil {
			keys = []apikeysvc.Key{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(keys); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "输出 JSON 失败：%v\n", err)
			return 1
		}
		return 0
	}
	if len(keys) == 0 {
		_, _ = fmt.Fprintln(os.Stdout, "暂无 API Key。用 GoPanel apikey create 新建。")
		return 0
	}
	_, _ = fmt.Fprintf(os.Stdout, "API Key 功能：%s（共 %d 个）\n\n", enabledText(apikeysvc.Enabled()), len(keys))
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\t名称\t状态\t白名单\t创建时间\t备注")
	for _, k := range keys {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			k.ID, k.Name, enabledText(k.Enabled), strings.Join(k.Whitelist, ","),
			time.Unix(k.CreatedAt, 0).Format("2006-01-02 15:04"), k.Remark)
	}
	_ = tw.Flush()
	return 0
}

// enabledText 把布尔状态翻译为中文。
func enabledText(on bool) string {
	if on {
		return "启用"
	}
	return "停用"
}

// openAPIKeyDB 读取配置并打开数据库；失败时打印提示并返回 nil。
// 返回的退出码供调用方直接透传（配置/数据库类错误统一为 1）。
func openAPIKeyDB(confFlag, action string) (*gorm.DB, int) {
	confFile := resolveConfigFile(confFlag)
	cfg, err := config.Load(confFile)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "无法%s API Key：读取配置失败（%s）：%v\n", action, confFile, err)
		_, _ = fmt.Fprintln(os.Stderr, "提示：检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml 的 db 段")
		return nil, 1
	}
	anchorSQLitePath(cfg)
	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "无法%s API Key：数据库连接失败（%v）\n", action, err)
		_, _ = fmt.Fprintf(os.Stderr, "数据库摘要：%s\n", cfg.DB.Summary())
		_, _ = fmt.Fprintln(os.Stderr, "提示：检查 GOPANEL_DB_* / DB_* 环境变量或配置文件后重试")
		return nil, 1
	}
	// 屏蔽 GORM 的 record not found 等控制台日志，保持命令行输出干净
	db.Logger = db.Logger.LogMode(gormlogger.Silent)
	store.SetDefault(db)
	return db, 0
}

// closeAPIKeyDB 关闭数据库连接。
func closeAPIKeyDB(db *gorm.DB) {
	if db == nil {
		return
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// apiBaseURL 拼出本机调用地址（仅用于输出示例，不探测真实监听地址）。
func apiBaseURL(confFlag string) string {
	confFile := resolveConfigFile(confFlag)
	cfg, err := config.Load(confFile)
	if err != nil || cfg == nil {
		return "https://127.0.0.1:12395"
	}
	port := cfg.Server.Port
	if port <= 0 {
		port = config.DefaultPort
	}
	scheme := "https"
	if !cfg.Server.TLSEnable {
		scheme = "http"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d/api/manager/settings/apikey", scheme, port)
}

// resolveCreatedBy 把「创建人」落成真实用户 ID。
//
// API Key 鉴权把 CreatedBy 直接写进会话上下文，而会话里存的是**用户名**
// （登录 SessionManager.SetUser 与 /user/info 都按 username 查人）。填 "cli"
// 这类非用户标识虽然能过鉴权，但后台首屏 /user/info 会报「用户不存在」。
// 默认取首个管理员的用户名；显式传值则原样保留（自动化可指定别的账号）。
func resolveCreatedBy(value string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	u, err := userrepo.New().FirstUser()
	if err != nil || u == nil || u.Username == "" {
		return ""
	}
	return u.Username
}
