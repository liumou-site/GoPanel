package logger

import (
	"path/filepath"
	"testing"
)

// 单日志文件默认上限 20MB（配置文件 [log].max_size_mb 可覆盖）
func TestDefaultFileMaxSize20MB(t *testing.T) {
	if got := FileMaxSizeMB(); got != defaultFileMaxSizeMB {
		t.Fatalf("单日志默认上限应为 %dMB，实际 %dMB", defaultFileMaxSizeMB, got)
	}
}

// 配置文件加载后 Reload：日志目录与单文件上限的新值必须同时作用于
// 主日志与全部专用日志（db-init / upgrade / install），不能回落到工作目录。
func TestReloadFollowsConfigDirAndMaxSize(t *testing.T) {
	dir1 := t.TempDir()
	t.Setenv(EnvLogDir, dir1)
	t.Setenv(EnvLogOutput, `console,file`)
	Init()
	defer Close()

	Info(`主日志旧目录`)
	Sync()
	if fileTarget(filepath.Join(dir1, defaultLogFile)) == nil {
		t.Fatalf("Reload 前主日志应落在 %s", dir1)
	}

	dir2 := t.TempDir()
	const newMaxMB = 7
	restore := func() {
		explicitLogDir = ``
		fileMaxSize = int64(defaultFileMaxSizeMB) << 20
		invalidateLogDir()
	}
	defer restore()

	SetLogDir(dir2)
	SetFileMaxSizeMB(newMaxMB)
	Reload()

	// 四类日志在新目录各写一行
	DBInit(`数据库迁移完成`)
	UpgradeInfo(`发现新版本`)
	Install().Info(`初始化数据完成`)
	Info(`主日志新目录`)
	Sync()
	SyncDBInit()
	SyncUpgrade()
	SyncInstall()

	for _, name := range []string{defaultLogFile, dbInitLogFile, upgradeLogFile, installLogFile} {
		path := filepath.Join(dir2, name)
		target := openFileWriterTarget(path)
		if target == nil {
			t.Fatalf("Reload 后 %s 未在新目录打开: %s", name, path)
		}
		if target.writer.maxSize != int64(newMaxMB)<<20 {
			t.Fatalf("%s 单文件上限应为 %dMB，实际 %d 字节",
				name, newMaxMB, target.writer.maxSize)
		}
		if got := readFileOrFail(t, path); len(got) == 0 {
			t.Fatalf("Reload 后 %s 没有任何内容落盘", name)
		}
	}
}

// fileTarget 返回指定路径已登记的常驻写入器（不存在返回 nil）
func fileTarget(path string) *fileWriterTarget {
	fileTargetsMu.Lock()
	defer fileTargetsMu.Unlock()
	return fileTargets[path]
}
