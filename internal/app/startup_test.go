package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// 启动自检是主日志初始化后的第一条日志：版本与运行平台必须随这一条落到
// db-init.log —— 容器排障只读这个文件，缺了版本/平台字段就无法确认
// 「跑的是哪个版本、什么平台」。
func TestLogStartupConfigWritesVersionAndPlatform(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(`GOPANEL_LOG_DIR`, dir)
	t.Setenv(`GOPANEL_LOG_LEVEL`, `info`)
	t.Setenv(`GOPANEL_LOG_OUTPUT`, `console,file`)

	logger.Init()
	defer logger.CloseDBInit()
	defer logger.Close()

	logStartupConfig(&config.Config{Server: config.Server{Port: 12395}})
	logger.Sync()
	logger.SyncDBInit()

	got, err := os.ReadFile(filepath.Join(dir, `db-init.log`))
	if err != nil {
		t.Fatalf("读取 db-init.log 失败: %v", err)
	}
	line := string(got)
	if !strings.Contains(line, `"version":"`+bootstrap.Snapshot().Version+`"`) {
		t.Fatalf("启动自检缺少版本字段: %s", line)
	}
	if !strings.Contains(line, `"goos":"`+runtime.GOOS+`"`) ||
		!strings.Contains(line, `"goarch":"`+runtime.GOARCH+`"`) {
		t.Fatalf("启动自检缺少运行平台字段: %s", line)
	}
}
