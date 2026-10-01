package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
)

// cli_test.go 配置文件路径解析测试（对应 cli.go 的 resolveConfigFile）。

// ---------- 配置文件路径解析（环境变量优先于命令行） ----------

// clearConfigEnv 清空所有影响配置文件解析的环境变量，避免宿主机残留干扰。
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		config.EnvConfigFile, config.EnvConfigFileAlt,
		config.EnvConfDir, config.EnvConfDirAlt,
	} {
		t.Setenv(key, "")
	}
}

func TestResolveConfigFileDefault(t *testing.T) {
	clearConfigEnv(t)
	// 缺省配置源按存在性选择（探测点注入，不依赖真机文件系统）
	cases := []struct {
		name   string
		etc    bool // /etc/gopanel/config.toml 是否存在
		legacy bool // config/config.toml（相对路径）是否存在
		want   string
	}{
		{"系统配置存在时优先", true, false, config.EtcConfigFile},
		{"系统配置与旧配置同时存在时优先系统配置", true, true, config.EtcConfigFile},
		{"仅旧安装的相对配置存在时兼容回退", false, true, config.DefaultConfigFile},
		{"都不存在时指向系统配置目标位置", false, false, config.EtcConfigFile},
	}
	for _, tc := range cases {
		configExistsProbe = func(string) bool { return false }
		configExistsProbe = func(path string) bool {
			return (path == config.EtcConfigFile && tc.etc) ||
				(path == config.DefaultConfigFile && tc.legacy)
		}
		t.Cleanup(func() { configExistsProbe = configFileExists })
		if got := resolveConfigFile(""); got != tc.want {
			t.Errorf("%s: 默认配置路径 = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveConfigFileFromCli(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "gopanel.toml")
	if got := resolveConfigFile(path); got != path {
		t.Fatalf("命令行配置路径 = %q, want %q", got, path)
	}
}

// 传目录（-c config）自动补默认文件名，避免把目录当文件读
func TestResolveConfigFileDirToDefaultName(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	want := filepath.Join(dir, filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(dir); got != want {
		t.Fatalf("目录应补默认文件名: %q, want %q", got, want)
	}
}

// GOPANEL_CONFIG 优先于命令行参数
func TestResolveConfigFileEnvWinsOverCli(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(config.EnvConfigFile, "/data/env.toml")
	if got := resolveConfigFile("/cli/cli.toml"); got != "/data/env.toml" {
		t.Fatalf("GOPANEL_CONFIG 应优先于命令行: %q", got)
	}
}

// GOPANEL_CONFIG_FILE 为 GOPANEL_CONFIG 的兼容别名
func TestResolveConfigFileAlias(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(config.EnvConfigFileAlt, "/data/alias.toml")
	if got := resolveConfigFile("/cli/cli.toml"); got != "/data/alias.toml" {
		t.Fatalf("GOPANEL_CONFIG_FILE 未生效: %q", got)
	}
}

// GOPANEL_CONF_DIR（历史配置目录写法）按目录拼接 config.toml
func TestResolveConfigFileFromConfDir(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(config.EnvConfDir, "/etc/gopanel")
	want := filepath.Join("/etc/gopanel", filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(""); got != want {
		t.Fatalf("GOPANEL_CONF_DIR 未生效: %q, want %q", got, want)
	}
}

// 兼容别名 GOPANEL_CONFIG_DIR
func TestResolveConfigFileFromConfDirAlt(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(config.EnvConfDirAlt, "/opt/gopanel/conf")
	want := filepath.Join("/opt/gopanel/conf", filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(""); got != want {
		t.Fatalf("GOPANEL_CONFIG_DIR 未生效: %q, want %q", got, want)
	}
}

// ---------- 真值解析 ----------

func TestEnvBoolValue(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " true ", "yes", "Yes", "on", "y", "t"} {
		if !envBoolValue(v) {
			t.Errorf("%q 应为真值", v)
		}
	}
	for _, v := range []string{"", "0", "false", "off", "no", "n", "f", "v5.4.0", "  "} {
		if envBoolValue(v) {
			t.Errorf("%q 应为假值", v)
		}
	}
}

func TestErrorCodeForUnsupportedDBType(t *testing.T) {
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv(config.EnvConfDir, "")
	t.Setenv("DB_TYPE", "oracle")
	t.Setenv("GOPANEL_DB_TYPE", "")

	if _, err := config.Load(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Fatal("非法数据库类型应返回错误")
	}
}

// ---------- 启动自检日志落盘（Issue #113） ----------

// 自检两条日志必须写进 db-init.log，且回显最终生效的数据库类型与脱敏连接摘要——
// 这是 Issue #113 中「不支持的数据库类型: \"\"」最直接的排障入口。
func TestStartupSelfCheckGoesToDBInitLog(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", logDir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv(config.EnvConfDir, "")
	t.Setenv("GOPANEL_DB_TYPE", "")
	t.Setenv("GOPANEL_DB_HOST", "")
	t.Setenv("GOPANEL_DB_PASSWORD", "")
	t.Setenv("DB_TYPE", "postgres")
	t.Setenv("DB_HOST", "db.internal")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "gopanel")
	t.Setenv("DB_PASSWORD", "sup3rsecret")
	t.Setenv("DB_NAME", "gopanel")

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
		`"DB_TYPE":"postgres"`,
		`"GOPANEL_DB_TYPE":"(unset)"`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("db-init.log 缺少 %s\n实际内容: %s", want, content)
		}
	}
	if strings.Contains(content, "sup3rsecret") {
		t.Fatalf("db-init.log 泄露数据库密码: %s", content)
	}
}

// 配置加载失败（如 db.type 非法）时同样要留下自检快照，便于定位变量是否传进容器
func TestStartupSnapshotOnConfigFailure(t *testing.T) {
	logDir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", logDir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv(config.EnvConfDir, "")
	t.Setenv("DB_TYPE", "oracle")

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
	if !strings.Contains(content, `"DB_TYPE":"oracle"`) {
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
