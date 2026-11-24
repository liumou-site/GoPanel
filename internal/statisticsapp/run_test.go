package statisticsapp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// TestResolveConfigFile 覆盖统计端配置文件路径的三种来源：
// 显式配置路径优先、目录自动补文件名、无扩展名时保持原值。
func TestResolveConfigFile(t *testing.T) {
	t.Setenv(config.EnvConfigFile, ``)

	explicit := filepath.Join(t.TempDir(), `custom.toml`)
	if got := resolveConfigFile(explicit); got != explicit {
		t.Fatalf("显式配置路径应原样返回，got=%q want=%q", got, explicit)
	}

	dir := t.TempDir()
	want := filepath.Join(dir, filepath.Base(config.DefaultConfigFile))
	if got := resolveConfigFile(dir); got != want {
		t.Fatalf("目录应补默认配置文件名，got=%q want=%q", got, want)
	}

	envPath := filepath.Join(t.TempDir(), `env.toml`)
	t.Setenv(config.EnvConfigFile, envPath)
	if got := resolveConfigFile(`/ignored/config.toml`); got != envPath {
		t.Fatalf("环境变量应优先于 CLI 参数，got=%q want=%q", got, envPath)
	}
}

// TestCliConfigPath 只接受 `-c=` / `-config=` 形式（空格分隔写法忽略，避免误读旧编排）。
func TestCliConfigPath(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, ``},
		{[]string{`-c=config/a.toml`}, `config/a.toml`},
		{[]string{`-config=/etc/gopanel/b.toml`}, `/etc/gopanel/b.toml`},
		{[]string{`-c`, `config/c.toml`}, ``},
		{[]string{`--help`}, ``},
	}
	for _, c := range cases {
		if got := cliConfigPath(c.args); got != c.want {
			t.Errorf("cliConfigPath(%v) = %q，期望 %q", c.args, got, c.want)
		}
	}
}

// TestHasExactArg 参数匹配是精确比较（不接受前缀 / 子串）。
func TestHasExactArg(t *testing.T) {
	if !hasExactArg([]string{`-h`}, `-h`, `--help`) {
		t.Error("`-h` 应命中")
	}
	if hasExactArg([]string{`-h=1`}, `-h`) {
		t.Error("`-h=1` 不应命中")
	}
	if hasExactArg(nil, `-h`) {
		t.Error("空参数不应命中")
	}
}

// TestEnvTruthy 布尔环境变量解析（1/true/yes/on 为真，其它为假）。
func TestEnvTruthy(t *testing.T) {
	for _, v := range []string{`1`, `true`, `TRUE`, ` yes `, `on`} {
		t.Setenv(`GOPANEL_TEST_TRUTHY`, v)
		if !envTruthy(`GOPANEL_TEST_TRUTHY`) {
			t.Errorf("%q 应判为真", v)
		}
	}
	for _, v := range []string{``, `0`, `false`, `no`, `off`, `abc`} {
		t.Setenv(`GOPANEL_TEST_TRUTHY`, v)
		if envTruthy(`GOPANEL_TEST_TRUTHY`) {
			t.Errorf("%q 应判为假", v)
		}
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

// TestRunHelpAndVersion 帮助与版本号是纯输出路径：不读配置、不连库，退出码 0。
func TestRunHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{`-h`}, {`--help`}, {`help`}, {`-version`}, {`--version`}} {
		if code := run(args); code != 0 {
			t.Fatalf("run(%v) = %d，期望 0", args, code)
		}
	}
	t.Setenv(config.EnvVersion, `1`)
	if code := run(nil); code != 0 {
		t.Fatalf("GOPANEL_VERSION 为真时应打印版本并返回 0，实际 %d", code)
	}
}

// TestRunRejectsBadConfig 配置文件解析失败：打日志并返回非 0（容器 restart 策略据此重试）。
func TestRunRejectsBadConfig(t *testing.T) {
	t.Setenv(config.EnvVersion, ``)
	t.Setenv(config.EnvConfigFile, ``)
	path := filepath.Join(t.TempDir(), `bad.toml`)
	if err := os.WriteFile(path, []byte("this is not toml {{{"), 0o600); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}
	if code := run([]string{`-c=` + path}); code != 1 {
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

// prepareStartupEnv 准备一次「能跑通」的启动环境（临时配置文件 + 临时 SQLite）。
func prepareStartupEnv(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	conf := filepath.Join(dir, `config.toml`)
	if err := os.WriteFile(conf, nil, 0o600); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}
	t.Setenv(config.EnvVersion, ``)
	t.Setenv(config.EnvConfigFile, conf)
	t.Setenv(`GOPANEL_DB_TYPE`, `sqlite`)
	t.Setenv(`GOPANEL_DB_PATH`, filepath.Join(dir, `gopanel.db`))
	t.Setenv(`GOPANEL_LOG_OUTPUT`, `file`)
	t.Setenv(logger.EnvLogDir, filepath.Join(dir, `logs`))
}

// TestRunStartupChain 完整启动链路：配置 → 建库 → 迁移 → 装配引擎 → 启动 HTTP → 正常退出。
func TestRunStartupChain(t *testing.T) {
	prepareStartupEnv(t)
	stubServe(t, nil)
	if code := run(nil); code != 0 {
		t.Fatalf("正常启动应返回 0，实际 %d", code)
	}
}

// TestRunServeFailure 服务启动失败（端口占用等）必须以非 0 退出，
// 这样容器的 restart: unless-stopped 才会重试，而不是「起来了但没服务」。
func TestRunServeFailure(t *testing.T) {
	prepareStartupEnv(t)
	stubServe(t, errors.New(`listen tcp :12396: bind: address already in use`))
	if code := run(nil); code != 1 {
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
	t.Setenv(`GOPANEL_DB_PATH`, filepath.Join(blocker, `gopanel.db`))
	stubServe(t, nil)
	if code := run(nil); code != 1 {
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
