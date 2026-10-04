package logger

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// errTest 仅用于构造一条带 error 字段的日志，验证失败原因也会落盘。
var errTest = errors.New("systemctl 退出码 1")

// enterServiceLogPath 切换日志目录并把主 logger 置为 nil，
// 复现服务管理路径的真实状态：主日志未初始化，只有专用日志可用。
//
// 必须先 Init 再清空 Logger：logDir() 的解析结果按进程缓存
// （见 logdir.go 的 resolvedLogDir），只有 Init 会 invalidateLogDir，
// 否则本用例会写进上一个用例遗留的目录（同进程内多个 t.Setenv 场景的通用坑）。
func enterServiceLogPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv(EnvLogDir, dir)
	t.Setenv(EnvLogOutput, "console")
	Init()
	Logger = nil // 模拟 main.go 中服务管理分支早于 logger.Init 的真实时序
	t.Cleanup(func() {
		Logger = nil
		closeAllFileTargets()
	})
}

// 服务管理日志必须能在「主 logger 未初始化」时独立落盘。
//
// 这是本文件存在的全部理由：-install / -uninstall / -service 刻意排在
// logger.Init 之前执行（配置损坏、数据库不可达时也要能卸载），
// 若专用日志依赖主 logger，卸载失败就只剩终端上滚走的几行 stdout。
func TestServiceLogWritesWithoutMainLogger(t *testing.T) {
	dir := t.TempDir()
	enterServiceLogPath(t, dir)

	ServiceInfo("开始卸载系统服务", zap.String("service", "gopanel"))
	ServiceWarn("unit 文件仍然存在", zap.String("unit", "/etc/systemd/system/gopanel.service"))
	ServiceError("卸载系统服务失败：停止并删除 unit", zap.Error(errTest))
	SyncService()

	content := readFileOrFail(t, filepath.Join(dir, serviceLogFile))
	for _, want := range []string{
		`"message":"开始卸载系统服务"`,
		`"service":"gopanel"`,
		`"level":"warn"`,
		`"message":"unit 文件仍然存在"`,
		`"level":"error"`,
		`"message":"卸载系统服务失败：停止并删除 unit"`,
		"systemctl 退出码 1",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("service.log 缺少 %s\n实际内容: %s", want, content)
		}
	}
	// 主 logger 未就绪时不得 panic，也不该凭空生成主日志
	if _, err := os.Stat(filepath.Join(dir, defaultLogFile)); err == nil {
		t.Fatal("主 logger 未初始化时不应产生主日志文件")
	}
}

// service.log 追加语义：多次卸载的历史都要留住（谁在什么时候卸的）
func TestServiceLogAppendsAcrossResets(t *testing.T) {
	dir := t.TempDir()
	enterServiceLogPath(t, dir)

	ServiceInfo("第一次卸载")
	SyncService()
	ResetService() // 目录变化 / 重复初始化时重开，但不得截断历史
	ServiceInfo("第二次卸载")
	SyncService()

	content := readFileOrFail(t, filepath.Join(dir, serviceLogFile))
	if !strings.Contains(content, "第一次卸载") || !strings.Contains(content, "第二次卸载") {
		t.Fatalf("service.log 应保留历史，实际内容: %s", content)
	}
}

// 日志目录不可用时静默降级：绝不能因写不了日志而让卸载流程失败。
// 用「日志目录的父级是普通文件」构造 MkdirAll 必然失败的场景。
func TestServiceLogDegradesWhenDirUnusable(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("准备阻塞文件失败: %v", err)
	}
	// 目录全部候选失败后会回退到相对路径 data/logs（见 resolveLogDir），
	// 切到临时目录避免在仓库里留下 data/logs
	work := t.TempDir()
	origin, err := os.Getwd()
	if err != nil {
		t.Fatalf("获取工作目录失败: %v", err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatalf("切换工作目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origin) })

	t.Setenv(EnvLogDir, filepath.Join(blocker, "gopanel"))
	t.Setenv(EnvLogOutput, "console")
	// 不 panic 即为通过：ServiceLogger 返回 nil，记录被静默丢弃
	ServiceInfo("目录不可用时不应 panic")
	SyncService()
}
