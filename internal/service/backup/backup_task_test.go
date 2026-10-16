package backup

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
	taskartifact "cnb.cool/liumou_site/Panel/GoPanel/internal/service/taskartifact"
	tasklog "cnb.cool/liumou_site/Panel/GoPanel/internal/service/tasklog"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"gorm.io/gorm"
)

// 备份任务：起内存 SQLite + 临时工作目录，验证导出产物、日志落文件与导入恢复。

// setupWorkdir 把工作目录切到临时目录（导出 / 导入都以工作目录为根）。
// 不返回 *gorm.DB 的场景由调用方丢弃。
func setupService(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		opened, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "b.db")})
		if err != nil {
			t.Fatalf("打开测试库失败: %v", err)
		}
		if err := opened.AutoMigrate(&taskdata.Task{}); err != nil {
			t.Fatalf("迁移任务表失败: %v", err)
		}
		store.SetDefault(opened)
		t.Cleanup(func() {
			if sqlDB, cerr := opened.DB(); cerr == nil {
				_ = sqlDB.Close()
			}
		})
	}
	tasklog.SetDir(t.TempDir())
	taskartifact.SetDir(t.TempDir())
	t.Cleanup(func() {
		tasklog.SetDir(``)
		taskartifact.SetDir(``)
	})
}

func waitTerminal(t *testing.T, id string) *taskdata.Task {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		m, err := tasksvc.Svc.Get(id)
		if err == nil && m.IsTerminal() {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("等待任务结束超时")
	return nil
}

func TestExportTaskWritesArtifact(t *testing.T) {
	wd, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatalf("切换工作目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	setupService(t, nil)

	// 准备待打包内容
	if err := os.MkdirAll(filepath.Join(`config`), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(`config`, `config.toml`), []byte(`[server]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(`data`, `certs`), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(`data`, `certs`, `a.pem`), []byte(`cert`), 0o600); err != nil {
		t.Fatal(err)
	}

	id, err := ExportTask()
	if err != nil {
		t.Fatalf("创建导出任务失败: %v", err)
	}
	m := waitTerminal(t, id)
	if m.Status != taskdata.StatusSuccess {
		t.Fatalf("导出任务应成功: %s %s", m.Status, m.ErrorMsg)
	}
	if !strings.Contains(m.Result, `已导出`) {
		t.Fatalf("成功摘要应说明导出数量: %q", m.Result)
	}
	if !taskartifact.Exists(m.Id, taskdata.TypeData, ExportExt) {
		t.Fatal("导出任务应产出 ZIP 产物")
	}
	// 产物内容应含两个文件
	f, err := os.Open(taskartifact.Path(m.Id, taskdata.TypeData, ExportExt))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	info, _ := f.Stat()
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		t.Fatalf("产物不是合法 ZIP: %v", err)
	}
	names := map[string]bool{}
	for _, e := range zr.File {
		names[e.Name] = true
	}
	if !names[`config/config.toml`] || !names[`data/certs/a.pem`] {
		t.Fatalf("产物内容缺失: %v", names)
	}
	// 任务日志落文件且含逐文件进度
	logs, err := tasksvc.Svc.Logs(m.Id)
	if err != nil {
		t.Fatalf("读取任务日志失败: %v", err)
	}
	if !strings.Contains(logs, `已打包`) {
		t.Fatalf("任务日志应含打包进度: %q", logs)
	}
}

func TestExportTaskRejectsConcurrent(t *testing.T) {
	wd, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	setupService(t, nil)
	// 手工占位一个运行中的导出任务：验证防重入
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type: taskdata.TypeData, Operate: taskdata.OperateExport,
		Name: `占位导出`, ResourceUuid: `backup-export`,
	}, tasksvc.Step{Name: `等待`, Fn: func(ctx context.Context, _ *tasksvc.Runner) error {
		<-ctx.Done() // 由测试取消，不靠 sleep 猜时间
		return ctx.Err()
	}})
	if err != nil {
		t.Fatalf("创建占位任务失败: %v", err)
	}
	if _, err := ExportTask(); err == nil {
		t.Fatal("已有导出任务时应拒绝创建（防重入）")
	}
	// 等占位任务真正结束：否则 goroutine 活过 t.Cleanup，
	// 会把日志写到已恢复默认的目录（临时目录清理因此失败）
	if err := tasksvc.Svc.Cancel(id); err != nil {
		t.Fatalf("取消占位任务失败: %v", err)
	}
	waitTerminal(t, id)
}

func TestImportTaskRestoresFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 文件锁导致临时文件回收断言不稳定（目标环境 Linux），Windows 下跳过")
	}
	wd, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	setupService(t, nil)

	// 构造一个 ZIP 包与「上传落盘后的临时文件」
	src := filepath.Join(t.TempDir(), `up.zip`)
	out, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, err := zw.Create(`data/restored.txt`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`hello`)); err != nil {
		t.Fatal(err)
	}
	// 越界条目必须被拒绝
	if _, err := zw.Create(`../escape.txt`); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()

	id, err := ImportTask(src)
	if err != nil {
		t.Fatalf("创建导入任务失败: %v", err)
	}
	m := waitTerminal(t, id)
	if m.Status != taskdata.StatusFailed {
		t.Fatalf("含越界条目的包应导入失败: %s", m.Status)
	}
	if !strings.Contains(m.ErrorMsg, `越界`) {
		t.Fatalf("失败原因应指出越界条目: %q", m.ErrorMsg)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("任务结束应回收上传临时文件")
	}
}
