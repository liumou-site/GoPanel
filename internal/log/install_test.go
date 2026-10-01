package logger

import (
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// 安装向导日志仅写专用文件 install.log（不刷主日志），单文件上限取全局默认 20MB
func TestInstallWritesDedicatedFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvLogDir, dir)
	t.Setenv(EnvLogOutput, `console,file`)
	Init()
	defer Close()

	Install().Info(`初始化数据完成`, zap.String(`step`, `admin`))
	SyncInstall()

	dedicated := readFileOrFail(t, filepath.Join(dir, installLogFile))
	if !strings.Contains(dedicated, `"message":"初始化数据完成"`) || !strings.Contains(dedicated, `"step":"admin"`) {
		t.Fatalf("install.log 缺少安装明细，实际内容: %s", dedicated)
	}
	target := fileTarget(filepath.Join(dir, installLogFile))
	if target == nil {
		t.Fatal("install.log 应登记到统一文件目标")
	}
	if target.writer.maxSize != int64(defaultFileMaxSizeMB)<<20 {
		t.Fatalf("install.log 上限应为默认 %dMB，实际 %d 字节",
			defaultFileMaxSizeMB, target.writer.maxSize)
	}

	// 安装明细不进主日志（文件 / 终端均不刷安装进度）
	Sync()
	main := readFileOrFail(t, filepath.Join(dir, defaultLogFile))
	if strings.Contains(main, `初始化数据完成`) {
		t.Fatalf("安装明细不应进主日志，实际内容: %s", main)
	}
}
