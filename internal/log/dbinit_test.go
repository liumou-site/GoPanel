package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// 数据库初始化日志双写：
//   - 专用文件 db-init.log：完整明细，每次启动覆盖（O_TRUNC）
//   - 主日志 gopanel.log：同步双写相同内容（含逐表明细，终端 INFO / 文件 DEBUG）

func TestDBInitOverwriteAndDualWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(`GOPANEL_LOG_DIR`, dir)
	t.Setenv(`GOPANEL_LOG_LEVEL`, `info`)
	t.Setenv(`GOPANEL_LOG_OUTPUT`, `console,file`)

	// 模拟上一次启动遗留的旧内容：验证专用文件被整体覆盖而非追加
	old := filepath.Join(dir, `db-init.log`)
	if err := os.WriteFile(old, []byte(`old-startup-garbage`), 0o644); err != nil {
		t.Fatalf("写入旧文件失败: %v", err)
	}

	Init()
	defer CloseDBInit()
	defer Close()
	DBInitStart(`数据库迁移开始`, zap.Int(`tables`, 2))
	DBInit(`数据库迁移完成`, zap.String(`table`, `upstream`))
	DBInit(`数据库迁移完成`, zap.String(`table`, `reverse_proxy`))
	DBInitEnd(`数据库迁移全部完成`, zap.Int(`tables`, 2))
	Sync()
	SyncDBInit()

	// 专用文件：完整明细 + 覆盖旧内容
	got, err := os.ReadFile(old)
	if err != nil {
		t.Fatalf("读取专用日志失败: %v", err)
	}
	content := string(got)
	if strings.Contains(content, `old-startup-garbage`) {
		t.Fatal("专用日志应被覆盖，不应保留上次启动的旧内容")
	}
	for _, want := range []string{`"message":"数据库迁移开始"`, `"table":"upstream"`, `"table":"reverse_proxy"`, `"message":"数据库迁移全部完成"`} {
		if !strings.Contains(content, want) {
			t.Fatalf("专用日志缺少 %s，实际内容: %s", want, content)
		}
	}

	// 主日志文件：双写——开始/结束汇总与逐表明细都应在
	mainLog, err := os.ReadFile(filepath.Join(dir, `gopanel.log`))
	if err != nil {
		t.Fatalf("读取主日志失败: %v", err)
	}
	main := string(mainLog)
	for _, want := range []string{
		`"message":"数据库迁移开始"`,
		`"message":"数据库迁移全部完成"`,
		`"table":"upstream"`,
		`"table":"reverse_proxy"`,
	} {
		if !strings.Contains(main, want) {
			t.Fatalf("主日志应双写 %s，实际内容: %s", want, main)
		}
	}
}

// DBInitError 同样双写：失败表与错误原因同时落主日志与专用文件
func TestDBInitErrorDualWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(`GOPANEL_LOG_DIR`, dir)
	t.Setenv(`GOPANEL_LOG_OUTPUT`, `console,file`)

	Init()
	defer CloseDBInit()
	defer Close()
	DBInitError(`数据库迁移失败`, zap.String(`table`, `kv`), zap.String(`reason`, `boom`))
	Sync()
	SyncDBInit()

	for _, file := range []string{`gopanel.log`, `db-init.log`} {
		content := readFileOrFail(t, filepath.Join(dir, file))
		for _, want := range []string{`"message":"数据库迁移失败"`, `"table":"kv"`, `"reason":"boom"`} {
			if !strings.Contains(content, want) {
				t.Fatalf("%s 应双写错误明细 %s，实际内容: %s", file, want, content)
			}
		}
	}
}
