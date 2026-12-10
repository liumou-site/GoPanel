package statisticsapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// TestAssetsSource 启动自检里的资源来源判定：磁盘优先、嵌入兜底、缺失要点名成 missing
func TestAssetsSource(t *testing.T) {
	t.Run(`磁盘产物优先`, func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, `index.html`), []byte(`<html></html>`), 0o600); err != nil {
			t.Fatalf("准备磁盘产物失败: %v", err)
		}
		if got := assetsSource(fstest.MapFS{`index.html`: {Data: []byte(`x`)}}, dir); strings.Compare(got, `disk:`+dir) != 0 {
			t.Fatalf("应优先报告磁盘产物，实际 %q", got)
		}
	})

	t.Run(`嵌入产物`, func(t *testing.T) {
		embedded := fstest.MapFS{`index.html`: {Data: []byte(`<html></html>`)}}
		if got := assetsSource(embedded, filepath.Join(t.TempDir(), `missing`)); strings.Compare(got, `embed`) != 0 {
			t.Fatalf("磁盘缺失时应回退嵌入产物，实际 %q", got)
		}
	})

	t.Run(`缺失`, func(t *testing.T) {
		if got := assetsSource(nil, ``); strings.Compare(got, `missing`) != 0 {
			t.Fatalf("无资源时应报告 missing，实际 %q", got)
		}
	})
}

// 启动自检必须把日志链路状态写进 db-init.log：容器里日志文件打不开时，
// 只看「统计端启动自检」就能知道文件日志是否已降级，不用再翻裸 stderr。
func TestStartupReportIncludesLogChainStatus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(logger.EnvLogDir, dir)
	t.Setenv(logger.EnvLogOutput, `console,file`)
	logger.SetLogDir(dir)
	InitForTest(t)
	defer logger.SetLogDir(``)
	defer logger.Close()
	defer logger.CloseDBInit()

	logStartupReport(startupReport{
		Version: `test`, Commit: `deadbeef`, ConfigFile: `config.toml`,
		ConfigFound: false, Port: 12396, DBSummary: `type=postgres host=db:5432`,
		Assets: `embed`,
	})
	logger.SyncDBInit()

	content := readStatisticsFile(t, filepath.Join(dir, `db-init.log`))
	for _, want := range []string{
		`"log_output":"console,file"`,
		`"log_dir":"` + dir + `"`,
		`"log_file":"` + filepath.Join(dir, `gopanel.log`) + `"`,
		`"log_file_active":true`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf(`db-init.log 缺少日志链路字段 %s: %s`, want, content)
		}
	}
}

// 环境变量自检要能看到 GOPANEL_DB_DATABASE 未设置，而不是只给一个空库名摘要。
func TestStartupEnvSnapshotMarksUnsetDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(logger.EnvLogDir, dir)
	t.Setenv(logger.EnvLogOutput, `file`)
	t.Setenv(`GOPANEL_DB_DATABASE`, ``)
	logger.SetLogDir(dir)
	InitForTest(t)
	defer logger.SetLogDir(``)
	defer logger.Close()
	defer logger.CloseDBInit()

	logStartupEnv()
	logger.SyncDBInit()

	content := readStatisticsFile(t, filepath.Join(dir, `db-init.log`))
	if !strings.Contains(content, `"GOPANEL_DB_DATABASE":"(unset)"`) {
		t.Fatalf(`自检未标记 GOPANEL_DB_DATABASE 未设置: %s`, content)
	}
}

func InitForTest(t *testing.T) {
	t.Helper()
	logger.Init()
	t.Cleanup(func() {
		logger.Close()
		logger.CloseDBInit()
	})
}

func readStatisticsFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf(`读取 %s 失败: %v`, path, err)
	}
	return string(data)
}

// TestStartupConfigViewMasksDBPassword 生效配置自检必须输出最终库名 / 主机 / 端口，
// 同时密码只保留长度，不能把明文带进日志。
func TestStartupConfigViewMasksDBPassword(t *testing.T) {
	cfg := config.Config{
		ConfigFile:  `/tmp/gopanel/config.toml`,
		ConfigFound: true,
		DB: config.DB{
			Type:     config.DriverPostgres,
			Host:     `host.docker.internal`,
			Port:     5432,
			User:     `gopanel-statistics`,
			Password: `super-secret-password`,
			Database: `gopanel_statistics`,
			Prefix:   `gp_`,
		},
		Statistics: config.Statistics{Port: 12396, Share: true, RemoteURL: `https://statistics.example.com`},
		Log:        config.LogConfig{Dir: `/app/logs`, Level: `info`, FileLevel: `debug`, MaxSizeMB: 20},
		Sys:        config.Sys{Env: `prod`},
	}
	view := startupConfigViewOf(cfg, logger.ChainStatus{Dir: `/app/logs`, Output: `console,file`})
	if view.DBDatabase != `gopanel_statistics` {
		t.Fatalf("应输出最终库名，实际 %q", view.DBDatabase)
	}
	if view.DBHost != `host.docker.internal` || view.DBPort != `5432` {
		t.Fatalf("应输出最终主机/端口，实际 %q:%q", view.DBHost, view.DBPort)
	}
	if strings.Contains(view.DBPassword, `super-secret-password`) || !strings.HasPrefix(view.DBPassword, `****`) {
		t.Fatalf("密码必须脱敏，实际 %q", view.DBPassword)
	}
	if view.StatisticsPort != 12396 || view.LogOutput != `console,file` {
		t.Fatalf("统计端口/日志输出未写入快照: %+v", view)
	}

	cfg.DB.Password = ``
	if got := startupConfigViewOf(cfg, logger.ChainStatus{Dir: `/app/logs`, Output: `console`}).DBPassword; got != `(empty)` {
		t.Fatalf("空密码应显示 (empty)，实际 %q", got)
	}
}
