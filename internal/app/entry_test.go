package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	safesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/safeentry"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// ---------- 参数解析：-se / -sr ----------

func TestParseArgsEntryFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"裸 -se", []string{"-se"}, cliOptions{entry: true}},
		{"双横线 --se", []string{"--se"}, cliOptions{entry: true}},
		{"-entry 长名", []string{"-entry"}, cliOptions{}},
		{"-entry=1", []string{"-entry=1"}, cliOptions{entry: true}},
		{"-se=URL 作为站点前缀", []string{"-se=https://panel.example.com"}, cliOptions{entry: true, baseURL: "https://panel.example.com"}},
		{"裸 -sr", []string{"-sr"}, cliOptions{reset: true}},
		{"--sr", []string{"--sr"}, cliOptions{reset: true}},
		{"-reset-entry=on 视为开关", []string{"-reset-entry=on"}, cliOptions{reset: true}},
		{"-reset-entry=host:port 作为站点前缀", []string{"-reset-entry=panel:8443"}, cliOptions{reset: true, baseURL: "panel:8443"}},
		{"-se 与 -c 混合", []string{"-c=/tmp/a.toml", "-se"}, cliOptions{config: "/tmp/a.toml", entry: true}},
		{"-se 与 -version 混合（版本优先由 run 判定）", []string{"-version", "-se"}, cliOptions{version: true, entry: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// ---------- 选项合并与触发判定 ----------

func TestEntryOptionsOf(t *testing.T) {
	// 命令行命中：环境变量为空也应触发
	opts := entryOptionsOf(cliOptions{entry: true}, entryOptions{})
	if !entryRequested(opts) || !opts.show {
		t.Fatalf("命令行 -se 应触发打印: %+v", opts)
	}
	// 环境变量命中：命令行未传也应触发
	opts = entryOptionsOf(cliOptions{}, entryOptions{reset: true})
	if !entryRequested(opts) || !opts.reset {
		t.Fatalf("GOPANEL_ENTRY_RESET 应触发重置: %+v", opts)
	}
	// 站点前缀：命令行优先于环境变量
	opts = entryOptionsOf(cliOptions{entry: true, baseURL: "cli.example.com"}, entryOptions{base: "env.example.com"})
	if opts.base != "cli.example.com" {
		t.Fatalf("命令行站点前缀应优先: %q", opts.base)
	}
	// 都未命中时不触发
	if entryRequested(entryOptionsOf(cliOptions{}, entryOptions{})) {
		t.Fatal("未传任何入口参数时不应触发")
	}
}

func TestEntryFromEnv(t *testing.T) {
	t.Setenv(envEntry, "1")
	t.Setenv(envEntryReset, "")
	t.Setenv(envBaseURL, " https://env.example.com/ ")
	got := entryFromEnv()
	if !got.show || got.reset {
		t.Fatalf("GOPANEL_ENTRY=1 应只打开打印: %+v", got)
	}
	if got.base != "https://env.example.com/" {
		t.Fatalf("站点前缀未按原文读取（去空白）: %q", got.base)
	}
	t.Setenv(envEntry, "0")
	if entryFromEnv().show {
		t.Fatal("GOPANEL_ENTRY=0 应视为假值")
	}
}

// ---------- 输出内容 ----------

func TestPrintEntryDisabled(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{}, []string{"http://panel.example.com"})
	out := buf.String()
	if !strings.Contains(out, "安全入口未启用") {
		t.Fatalf("未启用时应明确提示: %s", out)
	}
	if !strings.Contains(out, "http://panel.example.com/login") {
		t.Fatalf("未启用时应给出普通登录地址: %s", out)
	}
	if strings.Contains(out, "相对路径") {
		t.Fatalf("未启用时不应给出入口相对路径: %s", out)
	}
}

// 未启用 + 多网卡：每条入口都要有完整登录地址（没有随机路径要拼）
func TestPrintEntryDisabledMultipleBases(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{}, []string{"http://192.168.1.10:12395", loopbackBase})
	out := buf.String()
	for _, want := range []string{
		"登录地址: http://192.168.1.10:12395/login",
		"登录地址: http://127.0.0.1:18080/login",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少 %q\n实际内容: %s", want, out)
		}
	}
}

// 显式站点地址（域名 / 反代）只有一条：输出形状与历史版本完全一致
func TestPrintEntryEnabled(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{Enabled: true, Path: "x7k2m9qd", LoginURL: "/x7k2m9qd/login"},
		[]string{"https://panel.example.com"})
	out := buf.String()
	for _, want := range []string{
		"安全入口已启用",
		"登录地址: https://panel.example.com/#/x7k2m9qd/login",
		"相对路径: #/x7k2m9qd/login",
		"入口基路径: /x7k2m9qd",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少 %q\n实际内容: %s", want, out)
		}
	}
	if strings.Contains(out, "其它入口") {
		t.Fatalf("单条地址时不应出现「其它入口」: %s", out)
	}
}

// 多网卡：每条入口都给完整登录 URL（不再让用户拿前缀自己拼随机路径）
func TestPrintEntryEnabledMultipleBases(t *testing.T) {
	var buf bytes.Buffer
	bases := []string{"http://192.168.1.10:12395", "http://10.0.0.2:12395", loopbackBase}
	printEntry(&buf, safesvc.SafeEntryInfo{Enabled: true, Path: "x7k2m9qd", LoginURL: "/x7k2m9qd/login"}, bases)
	out := buf.String()
	wants := []string{
		"登录地址: http://192.168.1.10:12395/#/x7k2m9qd/login",
		"其它入口:",
		"  http://10.0.0.2:12395/#/x7k2m9qd/login",
		"  http://127.0.0.1:18080/#/x7k2m9qd/login",
		"相对路径: #/x7k2m9qd/login",
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少 %q\n实际内容: %s", want, out)
		}
	}
	// 每条入口都要能直接点开：三条完整登录 URL 一条不少
	for _, base := range bases {
		want := base + "/#/x7k2m9qd/login"
		if strings.Count(out, want) != 1 {
			t.Fatalf("每条入口都应有完整登录地址 %q（实际 %d 次）: %s", want, strings.Count(out, want), out)
		}
	}
	// 不应再出现「只给前缀、要用户自己拼」的形状
	if strings.Contains(out, "其它网卡入口（后接相对路径即为完整地址）") {
		t.Fatalf("不应再让用户自己拼相对路径: %s", out)
	}
}

// 列表为空属异常入参：不 panic，按本机回环兜底打印
func TestPrintEntryEmptyBases(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{}, nil)
	if !strings.Contains(buf.String(), "/login") {
		t.Fatalf("空列表应兜底打印回环登录地址: %s", buf.String())
	}
}

// 「已启用但路径为空」属于异常中间态（仅启用未生成），按未启用处理并提示，避免打印 /login 之外的半成品地址
func TestPrintEntryEnabledWithoutPath(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{Enabled: true}, []string{"http://a.com"})
	if !strings.Contains(buf.String(), "安全入口未启用") {
		t.Fatalf("路径为空时应按未启用提示: %s", buf.String())
	}
}

// ---------- 端到端：读库打印 / 重置落库 ----------

// newEntryConfig 建一个临时 SQLite 配置并完成迁移。
func newEntryConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := &config.Config{
		Server: config.Server{Port: 12395},
		DB:     config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "entry.db")},
	}
	db, err := store.Open(cfg.DB)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	t.Cleanup(func() { safesvc.ResetSafeEntryCacheForTest() })
	return cfg
}

// 未启用安全入口时 runEntry 应打印普通登录地址并以 0 退出
func TestRunEntryDisabled(t *testing.T) {
	cfg := newEntryConfig(t)
	if code := runEntry(cfg, entryOptions{show: true, base: "https://panel.example.com"}); code != 0 {
		t.Fatalf("退出码应为 0: %d", code)
	}
}

// 启用后 runEntry 打印的入口与库中一致；-sr 重置后入口变更且落库
func TestRunEntryEnabledAndReset(t *testing.T) {
	cfg := newEntryConfig(t)
	enabled, err := safesvc.SafeEntry.SetEnabled(true)
	if err != nil {
		t.Fatalf("启用安全入口失败: %v", err)
	}
	if enabled.Path == "" {
		t.Fatal("启用后应生成随机路径")
	}

	// 打印出的入口 = 库中当前入口
	if got := safesvc.SafeEntry.LoginEntryPath(); got != "/"+enabled.Path+"/login" {
		t.Fatalf("登录入口路径不符: %q", got)
	}

	// 重置：返回新路径，且与旧路径不同（同库同长度，随机不重复概率极高）
	// （重置路径与查询路径共用 printEntry，输出形状一致）
	if code := runEntry(cfg, entryOptions{reset: true}); code != 0 {
		t.Fatalf("重置退出码应为 0: %d", code)
	}
	after := safesvc.SafeEntry.Info()
	if after.Path == "" || after.Path == enabled.Path {
		t.Fatalf("重置后路径应变更: 旧=%q 新=%q", enabled.Path, after.Path)
	}
	if after.LoginURL != "/"+after.Path+"/login" {
		t.Fatalf("重置后登录地址不符: %q", after.LoginURL)
	}
}

// 配置加载失败（非法 db.type）时不应 panic，也不需要非零退出码
func TestRunEntryCommandConfigFailure(t *testing.T) {
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv("DB_TYPE", "oracle")
	t.Setenv("GOPANEL_DB_TYPE", "")
	if code := runEntryCommand(filepath.Join(t.TempDir(), "missing.toml"), entryOptions{show: true}); code != 0 {
		t.Fatalf("配置非法时退出码应为 0（排障命令不阻断容器）: %d", code)
	}
}
