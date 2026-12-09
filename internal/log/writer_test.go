package logger

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"
)

// Issue #113 回归：数据库初始化日志与主日志必须共用同一个写入器，
// 否则「上一次初始化」留下的句柄会让本次 O_TRUNC 后的内容写进失效 fd，
// db-init.log 里看不到启动自检与首个失败原因。
func TestDBInitLoggerSharesWriterWithMainLog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	Init()
	defer Close()
	defer CloseDBInit()

	// 同路径只能存在一个目标：两次获取必须是同一实例
	first := openFileWriterTarget(dbInitLogPath())
	second := openFileWriterTarget(dbInitLogPath())
	if first == nil || second == nil {
		t.Fatal("文件日志目标不应为 nil")
	}
	if first != second {
		t.Fatal("同一路径必须复用同一个写入器")
	}
	if strings.Compare(first.logPath, filepath.Join(dir, "db-init.log")) != 0 {
		t.Fatalf("目标路径错误: %s", first.logPath)
	}
	// 主日志与 db-init 是两个不同文件，目标也必须相互独立
	main := openFileWriterTarget(logFilePath())
	if main == first {
		t.Fatal("主日志与 db-init 日志不应共用同一写入器")
	}
}

// 覆盖语义 + 内容完整性：旧内容被清掉，新写入全部落盘
func TestDBInitLogOverwritesAndKeepsEveryLine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	Init()
	defer Close()
	defer CloseDBInit()

	path := filepath.Join(dir, "db-init.log")
	if err := os.WriteFile(path, []byte("上次启动遗留内容\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	logger := DBInitLogger()
	if logger == nil {
		t.Fatal("DBInitLogger 不应为 nil")
	}
	for i := 0; i < 30; i++ {
		logger.Info("启动环境变量自检", zap.Int("i", i))
	}
	if err := logger.Sync(); err != nil {
		t.Fatalf("落盘失败: %v", err)
	}

	content := readFileOrFail(t, path)
	if strings.Contains(content, "上次启动遗留内容") {
		t.Fatal("db-init.log 应被覆盖，不应保留上次启动的旧内容")
	}
	if got := strings.Count(content, "\n"); got != 30 {
		t.Fatalf("db-init.log 写入不完整：%d 行，want 30", got)
	}
}

// 并发写入不丢行：启动期「自检」与「数据库连接/迁移」日志可能来自不同 goroutine
func TestDBInitLogConcurrentWritesKeepEveryLine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	Init()
	defer Close()
	defer CloseDBInit()

	const workers = 8
	const perWorker = 25
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				DBInit("数据库迁移完成", zap.Int("worker", worker), zap.Int("seq", j))
			}
		}(i)
	}
	wg.Wait()
	SyncDBInit()

	content := readFileOrFail(t, filepath.Join(dir, "db-init.log"))
	if got, want := strings.Count(content, "\n"), workers*perWorker; got != want {
		t.Fatalf("并发写入丢失日志：%d 行，want %d", got, want)
	}
}

// 主日志文件写入器并发安全（RotatingFileWriter 依赖 lockedWriteSyncer 串行化）
func TestMainLogConcurrentWritesKeepEveryLine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "console,file")
	Init()
	defer Close()
	defer CloseDBInit()

	const workers = 8
	const perWorker = 25
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				Info("HTTP访问", zap.Int("worker", worker), zap.Int("seq", j))
			}
		}(i)
	}
	wg.Wait()
	Sync()

	content := readFileOrFail(t, filepath.Join(dir, "gopanel.log"))
	if got, want := strings.Count(content, "\n"), workers*perWorker; got != want {
		t.Fatalf("主日志并发写入丢失：%d 行，want %d", got, want)
	}
}

// 路径变化（如测试切换日志目录）时必须换用新文件，不能继续写旧句柄。
// 真实流程中环境变量 / 配置目录变化后会重新 Init，故这里同样经 Init 失效目录缓存。
func TestFileWriterTargetFollowsPathChange(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", first)
	Init()
	a := openFileWriterTarget(logFilePath())
	t.Setenv("GOPANEL_LOG_DIR", second)
	Init()
	defer Close()
	b := openFileWriterTarget(logFilePath())
	if a == b {
		t.Fatal("日志目录变化后应重新打开文件目标")
	}
	if strings.Compare(b.logPath, filepath.Join(second, "gopanel.log")) != 0 {
		t.Fatalf("新目标路径错误: %s", b.logPath)
	}
}

// 日志目录不可创建时降级：返回 nil，不 panic（绝不阻断启动）
func TestOpenFileWriterTargetDegradesOnUnwritablePath(t *testing.T) {
	// 跨平台可靠：在临时目录放置同名「目录」占位，打开该路径必然失败
	// （/proc 等 Linux 专用路径在 Windows 上会解析为相对路径而可创建，不能复用）。
	blocked := filepath.Join(t.TempDir(), "gopanel.log")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf("建目录占位失败: %v", err)
	}
	if got := openFileWriterTarget(blocked); got != nil {
		t.Fatalf("不可写路径应返回 nil，实际 %+v", got)
	}
}

func readFileOrFail(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(data)
}

// Issue #113 现象回归：同一进程内两次「启动」之间夹着主日志写入时，
// 本次启动的自检内容必须完整落在 db-init.log。
//
// 旧实现（db-init 每次自行 O_TRUNC 打开文件、且不复用写入器）下，
// 第一次的句柄被第二次截断后失效，写进去的内容落在已被替换的 inode 上，
// 排障时看到的就是「db-init.log 里没有启动自检 / 没有失败原因」。
func TestRepeatedStartupKeepsSelfCheckInDBInitLog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPANEL_LOG_DIR", dir)
	t.Setenv("GOPANEL_LOG_OUTPUT", "file")
	path := filepath.Join(dir, "db-init.log")

	// 第一次启动：自检 + 主日志
	Init()
	first := DBInitLogger()
	if first == nil {
		t.Fatal("DBInitLogger 不应为 nil")
	}
	first.Info("服务启动自检", zap.String("db", "type=postgres"))
	Info("启动环境变量自检", zap.String("DB_TYPE", "postgres"))
	SyncDBInit()
	Sync()
	Close()

	// 第二次启动：只写自检，主日志同步产生内容
	Init()
	second := DBInitLogger()
	if second == nil {
		t.Fatal("DBInitLogger 不应为 nil")
	}
	second.Info("服务启动自检", zap.String("db", "type=mysql"))
	SyncDBInit()
	Sync()
	CloseDBInit()
	Close()

	content := readFileOrFail(t, path)
	if !strings.Contains(content, "type=mysql") {
		t.Fatalf("本次启动自检未落盘（旧实现的句柄失效）：%q", content)
	}
	if strings.Contains(content, "type=postgres") {
		t.Fatalf("db-init.log 应被本次启动覆盖：%q", content)
	}
}
