package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// cli_test.go 配置文件路径解析测试（对应 configfile.go 的 resolveConfigFile）。

// ---------- 配置文件路径解析（环境变量优先于命令行） ----------

// clearConfigEnv 清空所有影响配置文件解析的环境变量，避免宿主机残留干扰。
func clearConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv(config.EnvConfigFile, "")
}

func TestResolveConfigFileDefault(t *testing.T) {
	clearConfigEnv(t)
	// 缺省配置源按存在性选择（探测点注入，不依赖真机文件系统）
	cases := []struct {
		name       string
		etc        bool // /etc/gopanel/config.toml 是否存在
		installDir bool // 安装目录 config/config.toml（相对路径）是否存在
		want       string
	}{
		{"系统配置存在时优先", true, false, config.EtcConfigFile},
		{"系统配置与安装目录配置同时存在时优先系统配置", true, true, config.EtcConfigFile},
		{"仅安装目录配置存在时回退相对路径", false, true, config.DefaultConfigFile},
		{"都不存在时指向系统配置目标位置", false, false, config.EtcConfigFile},
	}
	for _, tc := range cases {
		configExistsProbe = func(path string) bool {
			return (strings.Compare(path, config.EtcConfigFile) == 0 && tc.etc) ||
				(strings.Compare(path, config.DefaultConfigFile) == 0 && tc.installDir)
		}
		t.Cleanup(func() { configExistsProbe = configFileExists })
		if got := resolveConfigFile(""); strings.Compare(got, tc.want) != 0 {
			t.Errorf("%s: 默认配置路径 = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveConfigFileFromCli(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "gopanel.toml")
	if got := resolveConfigFile(path); strings.Compare(got, path) != 0 {
		t.Fatalf("命令行配置路径 = %q, want %q", got, path)
	}
}

// 传目录（-c config）自动补默认文件名，避免把目录当文件读
func TestResolveConfigFileDirToDefaultName(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	want := filepath.Join(dir, filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(dir); strings.Compare(got, want) != 0 {
		t.Fatalf("目录应补默认文件名: %q, want %q", got, want)
	}
}

// GOPANEL_CONFIG 优先于命令行参数
func TestResolveConfigFileEnvWinsOverCli(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(config.EnvConfigFile, "/data/env.toml")
	if got := resolveConfigFile("/cli/cli.toml"); strings.Compare(got, "/data/env.toml") != 0 {
		t.Fatalf("GOPANEL_CONFIG 应优先于命令行: %q", got)
	}
}

// ---------- 默认主配置生成（ensureMainConfig） ----------

// TestEnsureMainConfigExisting 已存在的配置原样返回，不触发生成
func TestEnsureMainConfigExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("# keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	origin := defaultConfigWriteProbe
	defaultConfigWriteProbe = func(p, db, dir string) error { calls++; return nil }
	t.Cleanup(func() { defaultConfigWriteProbe = origin })
	if got := ensureMainConfig(path); strings.Compare(got, path) != 0 {
		t.Fatalf("已有配置应原样返回: %q", got)
	}
	if calls != 0 {
		t.Fatal("已存在的配置不应触发生成")
	}
}

// TestEnsureMainConfigMissing 缺失时生成到解析路径（含 sqlite 绝对路径重锚）
func TestEnsureMainConfigMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "gopanel", "config.toml")
	installDir := t.TempDir()
	origin := executableDirProbe
	executableDirProbe = func() string { return installDir }
	t.Cleanup(func() { executableDirProbe = origin })

	if got := ensureMainConfig(path); strings.Compare(got, path) != 0 {
		t.Fatalf("应生成到解析路径: %q, got %q", path, got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("默认配置未落盘: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantDB := filepath.Join(installDir, "data", "gopanel.db")
	if !strings.Contains(string(data), wantDB) {
		t.Fatalf("生成的配置应包含 sqlite 绝对路径 %s\n实际内容:\n%s", wantDB, data)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(cfg.InstallDir, installDir) != 0 {
		t.Fatalf("生成的配置应包含安装目录 %s，实际 %q", installDir, cfg.InstallDir)
	}
}

// TestEnsureMainConfigEtcFallback /etc 不可写时回退安装目录相对路径
func TestEnsureMainConfigEtcFallback(t *testing.T) {
	var wrote []string
	// 宿主机可能已有 /etc/gopanel/config.toml，注入「不存在」让本用例只验证回退逻辑
	originExists := configExistsProbe
	configExistsProbe = func(string) bool { return false }
	t.Cleanup(func() { configExistsProbe = originExists })
	origin := defaultConfigWriteProbe
	defaultConfigWriteProbe = func(p, db, dir string) error {
		wrote = append(wrote, p)
		if strings.Compare(p, config.EtcConfigFile) == 0 {
			return fmt.Errorf("permission denied")
		}
		return nil
	}
	t.Cleanup(func() { defaultConfigWriteProbe = origin })

	if got := ensureMainConfig(config.EtcConfigFile); strings.Compare(got, config.DefaultConfigFile) != 0 {
		t.Fatalf("/etc 不可写应回退 %q, got %q", config.DefaultConfigFile, got)
	}
	if len(wrote) != 2 || strings.Compare(wrote[0], config.EtcConfigFile) != 0 || strings.Compare(wrote[1], config.DefaultConfigFile) != 0 {
		t.Fatalf("生成尝试顺序不符: %v", wrote)
	}
}

// TestEnsureMainConfigAllFail 全部落点不可写时维持原路径（由 Load 走环境变量驱动）
func TestEnsureMainConfigAllFail(t *testing.T) {
	origin := defaultConfigWriteProbe
	defaultConfigWriteProbe = func(p, db, dir string) error { return fmt.Errorf("permission denied") }
	t.Cleanup(func() { defaultConfigWriteProbe = origin })

	if got := ensureMainConfig(config.EtcConfigFile); strings.Compare(got, config.EtcConfigFile) != 0 {
		t.Fatalf("全部失败应维持原路径: %q", got)
	}
}

// ---------- 真值解析 ----------

func TestEnvBoolValue(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " true ", "yes", "Yes", "on", "y", "t"} {
		if !EnvBoolValue(v) {
			t.Errorf("%q 应为真值", v)
		}
	}
	for _, v := range []string{"", "0", "false", "off", "no", "n", "f", "v5.4.0", "  "} {
		if EnvBoolValue(v) {
			t.Errorf("%q 应为假值", v)
		}
	}
}

func TestErrorCodeForUnsupportedDBType(t *testing.T) {
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv("GOPANEL_DB_TYPE", "oracle")

	if _, err := config.Load(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Fatal("非法数据库类型应返回错误")
	}
}

// ---------- 启动自检日志落盘（Issue #113） ----------

// 自检两条日志必须写进 db-init.log，且回显最终生效的数据库类型与脱敏连接摘要——
// 这是「不支持的数据库类型: \"\"」类问题最直接的排障入口。
func TestStartupSelfCheckGoesToDBInitLog(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", logDir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv("GOPANEL_DB_TYPE", "postgres")
	t.Setenv("GOPANEL_DB_HOST", "db.internal")
	t.Setenv("GOPANEL_DB_PORT", "5432")
	t.Setenv("GOPANEL_DB_USER", "gopanel")
	t.Setenv("GOPANEL_DB_PASSWORD", "sup3rsecret")
	t.Setenv("GOPANEL_DB_DATABASE", "gopanel")

	logger.Init()
	defer logger.Close()
	defer logger.CloseDBInit()

	confFile := filepath.Join(t.TempDir(), "missing.toml")
	cfg, err := config.Load(confFile)
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	logStartupConfig(cfg)
	logStartupSnapshot()
	logger.Sync()
	logger.SyncDBInit()

	data, err := os.ReadFile(filepath.Join(logDir, "db-init.log"))
	if err != nil {
		t.Fatalf("读取 db-init.log 失败: %v", err)
	}
	content := string(data)
	for _, want := range []string{
		`"message":"服务启动自检"`,
		`"message":"启动环境变量自检（未设置的显示 (unset)，敏感值已脱敏）"`,
		`"db":"type=postgres host=db.internal:5432 database=gopanel user=gopanel`,
		`"GOPANEL_DB_TYPE":"postgres"`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("db-init.log 缺少 %s\n实际内容: %s", want, content)
		}
	}
	if strings.Contains(content, "sup3rsecret") {
		t.Fatalf("db-init.log 泄露数据库密码: %s", content)
	}
}

// 配置加载失败（如 db.type 非法）时同样要留下自检快照，便于定位变量取值问题
func TestStartupSnapshotOnConfigFailure(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", logDir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv("GOPANEL_DB_TYPE", "oracle")

	logger.Init()
	defer logger.Close()
	defer logger.CloseDBInit()

	if _, err := config.Load(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Fatal("非法 db.type 应报错")
	}
	logger.DBInitError("加载配置失败", zap.String("config", "missing.toml"))
	logStartupSnapshot()
	logger.SyncDBInit()

	content := string(readFile(t, filepath.Join(logDir, "db-init.log")))
	if !strings.Contains(content, `"message":"加载配置失败"`) {
		t.Fatalf("缺少失败原因: %s", content)
	}
	if !strings.Contains(content, `"GOPANEL_DB_TYPE":"oracle"`) {
		t.Fatalf("缺少环境变量自检（应回显实际取值 oracle）: %s", content)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return data
}

// ---------- SQLite 相对路径重锚（anchorSQLitePath） ----------

// withWorkDir 临时切换工作目录（测试结束恢复）
func withWorkDir(t *testing.T, dir string) {
	t.Helper()
	origin, err := os.Getwd()
	if err != nil {
		t.Fatalf("获取工作目录失败: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("切换工作目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origin) })
}

// TestAnchorSQLitePath 相对 sqlite 路径在「当前目录不存在」时按安装目录重锚：
// 覆盖 /etc/gopanel/config.toml（file = "data/gopanel.db"）+ 任意 cwd 执行
// 排障命令的线上场景（此前 SQLite 报 unable to open database file (14)）。
func TestAnchorSQLitePath(t *testing.T) {
	workDir := t.TempDir()    // 模拟任意 cwd（如 /var/log/gopanel）
	installDir := t.TempDir() // 模拟安装目录（可执行文件真实所在目录）
	if err := os.MkdirAll(filepath.Join(installDir, `data`), 0o755); err != nil {
		t.Fatal(err)
	}
	dbInInstall := filepath.Join(installDir, `data`, `gopanel.db`)
	if err := os.WriteFile(dbInInstall, []byte(`x`), 0o644); err != nil {
		t.Fatal(err)
	}

	origin := executableDirProbe
	executableDirProbe = func() string { return installDir }
	t.Cleanup(func() { executableDirProbe = origin })

	withWorkDir(t, workDir)

	t.Run(`当前目录与安装目录都没有库文件时重锚到安装目录`, func(t *testing.T) {
		cfg := &config.Config{}
		cfg.DB.Type = `sqlite`
		cfg.DB.Database = `data/gopanel.db`
		anchorSQLitePath(cfg)
		if strings.Compare(cfg.DB.Database, dbInInstall) != 0 {
			t.Fatalf("应重锚到安装目录 %s，实际 %s", dbInInstall, cfg.DB.Database)
		}
	})

	t.Run(`当前目录已存在库文件时维持原样`, func(t *testing.T) {
		if err := os.MkdirAll(filepath.Join(workDir, `data`), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workDir, `data`, `gopanel.db`), []byte(`x`), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg := &config.Config{}
		cfg.DB.Type = `sqlite`
		cfg.DB.Database = `data/gopanel.db`
		anchorSQLitePath(cfg)
		if strings.Compare(cfg.DB.Database, `data/gopanel.db`) != 0 {
			t.Fatalf("当前目录已有库文件应维持相对路径，实际 %s", cfg.DB.Database)
		}
	})

	t.Run(`绝对路径不改写`, func(t *testing.T) {
		cfg := &config.Config{}
		cfg.DB.Type = `sqlite`
		cfg.DB.Database = dbInInstall
		anchorSQLitePath(cfg)
		if strings.Compare(cfg.DB.Database, dbInInstall) != 0 {
			t.Fatalf("绝对路径不应改写，实际 %s", cfg.DB.Database)
		}
	})

	t.Run(`非 sqlite 类型不改写`, func(t *testing.T) {
		cfg := &config.Config{}
		cfg.DB.Type = `mysql`
		cfg.DB.Database = `data/gopanel`
		anchorSQLitePath(cfg)
		if strings.Compare(cfg.DB.Database, `data/gopanel`) != 0 {
			t.Fatalf("非 sqlite 类型不应改写，实际 %s", cfg.DB.Database)
		}
	})

	t.Run(`配置了 install_dir 时优先按它重锚`, func(t *testing.T) {
		withWorkDir(t, t.TempDir()) // 独立 cwd：前面的子测试已在原 cwd 放过库文件
		configuredDir := t.TempDir()
		dbInConfigured := filepath.Join(configuredDir, `data`, `gopanel.db`)
		if err := os.MkdirAll(filepath.Dir(dbInConfigured), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dbInConfigured, []byte(`x`), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg := &config.Config{InstallDir: configuredDir}
		cfg.DB.Type = `sqlite`
		cfg.DB.Database = `data/gopanel.db`
		anchorSQLitePath(cfg)
		if strings.Compare(cfg.DB.Database, dbInConfigured) != 0 {
			t.Fatalf("应按 install_dir 重锚到 %s，实际 %s", dbInConfigured, cfg.DB.Database)
		}
	})
}

// ---------- 安装目录锚定（applyInstallDir / absoluteConfigPath） ----------

// TestApplyInstallDir 配置的 install_dir 生效：进程 cwd 与 PanelWorkDir 都指向它，
// 从而让所有相对 data/... 路径与启动目录解耦。
func TestApplyInstallDir(t *testing.T) {
	origin, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	installDir := t.TempDir()
	t.Cleanup(func() {
		_ = os.Chdir(origin)
		util.SetPanelWorkDir("")
	})
	if err := applyInstallDir(&config.Config{InstallDir: installDir}); err != nil {
		t.Fatalf("锚定安装目录失败: %v", err)
	}
	got, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(got, installDir) != 0 {
		t.Fatalf("进程工作目录 = %q, want %q", got, installDir)
	}
	if strings.Compare(util.PanelWorkDir(), installDir) != 0 {
		t.Fatalf("PanelWorkDir = %q, want %q", util.PanelWorkDir(), installDir)
	}
}

// 未配置 install_dir 时保持原工作目录（开发态 / 无配置文件形态）
func TestApplyInstallDirEmptyKeepsWorkDir(t *testing.T) {
	workDir := t.TempDir()
	withWorkDir(t, workDir)
	t.Cleanup(func() { util.SetPanelWorkDir("") })
	util.SetPanelWorkDir("")
	if err := applyInstallDir(&config.Config{}); err != nil {
		t.Fatalf("空安装目录不应报错: %v", err)
	}
	got, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(got, workDir) != 0 {
		t.Fatalf("工作目录被意外改写: %q, want %q", got, workDir)
	}
}

// 相对路径与不存在的目录必须报错，避免静默切到错误位置散落数据
func TestApplyInstallDirRejectsBadPath(t *testing.T) {
	for _, dir := range []string{`relative/dir`, filepath.Join(t.TempDir(), `missing`)} {
		if err := applyInstallDir(&config.Config{InstallDir: dir}); err == nil {
			t.Fatalf("install_dir = %q 应报错", dir)
		}
	}
}

// 配置文件相对路径在切目录前固定为绝对路径
func TestAbsoluteConfigPath(t *testing.T) {
	withWorkDir(t, t.TempDir())
	got := absoluteConfigPath(config.DefaultConfigFile)
	if !filepath.IsAbs(got) {
		t.Fatalf("相对配置路径应转绝对: %q", got)
	}
	wantSuffix := filepath.Join(`config`, `config.toml`)
	if !strings.HasSuffix(got, wantSuffix) {
		t.Fatalf("绝对路径 = %q, 应以 %q 结尾", got, wantSuffix)
	}
	abs := config.EtcConfigFile
	if strings.Compare(absoluteConfigPath(abs), abs) != 0 {
		t.Fatalf("已是绝对路径不应改写: %q", abs)
	}
}
