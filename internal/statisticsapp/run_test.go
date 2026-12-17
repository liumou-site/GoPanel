package statisticsapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	statsvc "cnb.cool/liumou178/GoPanel/internal/service/statistics"
)

// TestResolveConfigFile 覆盖统计端配置文件路径的三种来源：
// 显式配置路径优先、目录自动补文件名、无扩展名时保持原值。
func TestResolveConfigFile(t *testing.T) {
	t.Setenv(config.EnvConfigFile, ``)

	explicit := filepath.Join(t.TempDir(), `custom.toml`)
	if got := resolveConfigFile(explicit); strings.Compare(got, explicit) != 0 {
		t.Fatalf("显式配置路径应原样返回，got=%q want=%q", got, explicit)
	}

	dir := t.TempDir()
	want := filepath.Join(dir, filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(dir); strings.Compare(got, want) != 0 {
		t.Fatalf("目录应补默认配置文件名，got=%q want=%q", got, want)
	}

	envPath := filepath.Join(t.TempDir(), `env.toml`)
	t.Setenv(config.EnvConfigFile, envPath)
	if got := resolveConfigFile(`/ignored/config.toml`); strings.Compare(got, envPath) != 0 {
		t.Fatalf("环境变量应优先于 CLI 参数，got=%q want=%q", got, envPath)
	}
}

// TestEnsureSQLiteDir 建 SQLite 数据文件父目录；非 sqlite 库直接跳过。
func TestEnsureSQLiteDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `nested`, `data`)
	ensureSQLiteDir(config.DB{Type: `sqlite`, Database: filepath.Join(dir, `gopanel.db`)})
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("SQLite 父目录应被创建: err=%v", err)
	}
	// 相对路径 / 无目录前缀：不创建任何东西且不报错
	ensureSQLiteDir(config.DB{Type: `sqlite`, Database: `gopanel.db`})
	// 非 sqlite 类型：不创建目录
	other := filepath.Join(t.TempDir(), `mysql-dir`)
	ensureSQLiteDir(config.DB{Type: `mysql`, Database: filepath.Join(other, `db`)})
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatalf("非 sqlite 类型不应创建目录")
	}
}

// TestApplyLogConfig 应用配置文件的 [log] 段（环境变量优先的口径由 logger 内部保证）。
func TestApplyLogConfig(t *testing.T) {
	t.Setenv(logger.EnvLogDir, ``)
	t.Setenv(logger.EnvLogLevel, ``)
	t.Setenv(logger.EnvLogFileLevel, ``)
	applyLogConfig(config.LogConfig{
		Dir:       t.TempDir(),
		Level:     `debug`,
		FileLevel: `warn`,
		MaxSizeMB: 8,
	})
	logger.Info(`统计端日志配置已应用（测试）`)
}

// TestRunRejectsBadConfig 配置文件解析失败：打日志并返回非 0（容器 restart 策略据此重试）。
func TestRunRejectsBadConfig(t *testing.T) {
	t.Setenv(config.EnvVersion, ``)
	t.Setenv(config.EnvConfigFile, ``)
	path := filepath.Join(t.TempDir(), `bad.toml`)
	if err := os.WriteFile(path, []byte("this is not toml {{{"), 0o600); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}
	if code := run(Options{ConfigPath: path}); code != 1 {
		t.Fatalf("非法配置应返回 1，实际 %d", code)
	}
}

// stubServe 替换 HTTP 启动入口：不打端口、不等信号，让 run 跑完整个启动链路。
func stubServe(t *testing.T, err error) {
	t.Helper()
	original := serveHTTP
	serveHTTP = func(*gin.Engine, string) error { return err }
	t.Cleanup(func() { serveHTTP = original })
}

// stubCollector 替换仓库指标后台采集：单测不访问 CNB / GitHub 外网。
func stubCollector(t *testing.T) {
	t.Helper()
	original := startRepoCollector
	startRepoCollector = func(*statsvc.Service) func() { return func() {} }
	t.Cleanup(func() { startRepoCollector = original })
}

// prepareStartupEnv 准备一次「能跑通」的启动环境（临时配置文件 + 临时 SQLite）。
func prepareStartupEnv(t *testing.T) {
	t.Helper()
	stubCollector(t)
	dir := t.TempDir()
	conf := filepath.Join(dir, `config.toml`)
	if err := os.WriteFile(conf, nil, 0o600); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}
	t.Setenv(config.EnvVersion, ``)
	t.Setenv(config.EnvConfigFile, conf)
	t.Setenv(`GOPANEL_DB_TYPE`, `sqlite`)
	t.Setenv(`GOPANEL_DB_DATABASE`, filepath.Join(dir, `gopanel.db`))
	t.Setenv(`GOPANEL_LOG_OUTPUT`, `file`)
	t.Setenv(logger.EnvLogDir, filepath.Join(dir, `logs`))
}

// TestRunStartupChain 完整启动链路：配置 → 建库 → 迁移 → 装配引擎 → 启动 HTTP → 正常退出。
func TestRunStartupChain(t *testing.T) {
	prepareStartupEnv(t)
	stubServe(t, nil)
	if code := run(Options{}); code != 0 {
		t.Fatalf("正常启动应返回 0，实际 %d", code)
	}
}

// TestRunServeFailure 服务启动失败（端口占用等）必须以非 0 退出，
// 这样容器的 restart: unless-stopped 才会重试，而不是「起来了但没服务」。
func TestRunServeFailure(t *testing.T) {
	prepareStartupEnv(t)
	stubServe(t, errors.New(`listen tcp :12396: bind: address already in use`))
	if code := run(Options{}); code != 1 {
		t.Fatalf("HTTP 启动失败应返回 1，实际 %d", code)
	}
}

// TestRunDBFailure 数据库不可用：启动中断并返回非 0（日志里带库摘要与排查 hint）。
func TestRunDBFailure(t *testing.T) {
	prepareStartupEnv(t)
	// 用一个「父路径是普通文件」的库路径：目录建不出来，SQLite 必然打不开
	blocker := filepath.Join(t.TempDir(), `blocker`)
	if err := os.WriteFile(blocker, []byte(`x`), 0o600); err != nil {
		t.Fatalf("准备阻断文件失败: %v", err)
	}
	t.Setenv(`GOPANEL_DB_DATABASE`, filepath.Join(blocker, `gopanel.db`))
	stubServe(t, nil)
	if code := run(Options{}); code != 1 {
		t.Fatalf("数据库不可用应返回 1，实际 %d", code)
	}
}

// TestSetAssetsIgnoresNil 注入 nil 不覆盖已有产物（只允许「有值时才设置」）。
func TestSetAssetsIgnoresNil(t *testing.T) {
	original := spaAssets
	t.Cleanup(func() { spaAssets = original })
	marker := fstest.MapFS{}
	SetAssets(marker)
	SetAssets(nil)
	if spaAssets == nil {
		t.Fatal("SetAssets(nil) 不应清空已有产物")
	}
}

// TestDBFailureHintMatchesDriver 排查提示必须跟实际驱动一致：
// PostgreSQL / MySQL 不能出现 sqlite 字样，否则会误导外部库用户。
func TestDBFailureHintMatchesDriver(t *testing.T) {
	cases := []struct {
		dbType string
		want   string
		deny   string
	}{
		{config.DriverSQLite, `sqlite`, `postgres`},
		{config.DriverPostgres, `postgres`, `sqlite`},
		{config.DriverMySQL, `mysql`, `sqlite`},
	}
	for _, tc := range cases {
		got := dbFailureHint(tc.dbType)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.deny) {
			t.Fatalf("dbFailureHint(%q)=%q，应包含 %q 且不含 %q", tc.dbType, got, tc.want, tc.deny)
		}
	}
	if got := dbFailureHint(config.DriverPostgres); !strings.Contains(got, `GOPANEL_DB_DATABASE`) {
		t.Fatalf("PostgreSQL hint 应提示设置库名，实际 %q", got)
	}
}
