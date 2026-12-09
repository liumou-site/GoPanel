package tasklog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 任务日志文件：命名 / 读写 / 轮转 / 覆盖行折叠。

func newTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := baseDir
	oldMax := maxFiles
	SetDir(dir)
	t.Cleanup(func() {
		SetDir(old)
		SetMaxFiles(oldMax)
	})
	return dir
}

// TestFileName 命名契约：<任务ID>_<类型>.task，且一定是单层文件名
func TestFileName(t *testing.T) {
	got := FileName(`3f2b1a4c-1111-2222-3333-444455556666`, `docker`)
	want := `3f2b1a4c-1111-2222-3333-444455556666_docker.task`
	if strings.Compare(got, want) != 0 {
		t.Fatalf(`命名不符: got %q want %q`, got, want)
	}
	// 恶意输入（路径分隔符 / 上跳）必须被压平为单层文件名
	for _, id := range []string{`../../etc/passwd`, `a/b`, `..`, ``} {
		name := FileName(id, `docker`)
		if strings.Compare(filepath.Base(name), name) != 0 {
			t.Fatalf(`ID %q 生成的 %q 不是单层文件名`, id, name)
		}
		if strings.Compare(filepath.Ext(name), FileSuffix) != 0 {
			t.Fatalf(`ID %q 生成的文件缺后缀: %q`, id, name)
		}
	}
	if name := FileName(`id`, `../upgrade`); strings.Compare(filepath.Base(name), name) != 0 {
		t.Fatalf(`类型里的分隔符未被过滤: %q`, name)
	}
}

// TestWriteRead 追加写、按末尾截取读取、文件不存在返回空串
func TestWriteRead(t *testing.T) {
	newTestDir(t)
	id, typ := `aaaabbbb-cccc-dddd-eeee-ffff00001111`, `docker`
	if strings.Compare(Read(id, typ, 0), ``) != 0 {
		t.Fatal(`文件不存在时应返回空串而不是报错`)
	}
	for i := 0; i < 3; i++ {
		if _, err := Write(id, typ, fmt.Sprintf("line-%d\n", i)); err != nil {
			t.Fatalf(`写入失败: %v`, err)
		}
	}
	all := Read(id, typ, 0)
	for i := 0; i < 3; i++ {
		if !contains(all, fmt.Sprintf("line-%d", i)) {
			t.Fatalf(`读取内容缺行 %d: %q`, i, all)
		}
	}
	// 内容不以换行结尾时补一个，避免下一条日志被拼接到同一行
	if _, err := Write(id, typ, `no-newline`); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	if _, err := Write(id, typ, `next`); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	if got := Read(id, typ, 0); !contains(got, "no-newline\nnext") {
		t.Fatalf(`缺少换行补齐: %q`, got)
	}
}

// TestRotateKeepsNewest 轮转：超出上限时删最旧，保留最新的 limit 份
func TestRotateKeepsNewest(t *testing.T) {
	dir := newTestDir(t)
	SetMaxFiles(3)
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 6; i++ {
		id := fmt.Sprintf(`task-%d`, i)
		if _, err := Write(id, `app`, fmt.Sprintf("log-%d\n", i)); err != nil {
			t.Fatalf(`写入失败: %v`, err)
		}
		// 修改时间递增，确保「最旧 = 序号最小」可判定
		path := filepath.Join(dir, FileName(id, `app`))
		mod := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatalf(`设置修改时间失败: %v`, err)
		}
	}
	if got := Count(); got != 6 {
		t.Fatalf(`轮转前应为 6 份，实际 %d`, got)
	}
	if removed := Rotate(); removed != 3 {
		t.Fatalf(`应删除 3 份，实际 %d`, removed)
	}
	if got := Count(); got != 3 {
		t.Fatalf(`轮转后应保留 3 份，实际 %d`, got)
	}
	// 保留的必须是最新的三份（task-3 / task-4 / task-5）
	for i := 0; i < 3; i++ {
		if Exists(fmt.Sprintf(`task-%d`, i), `app`) {
			t.Fatalf(`最旧的 task-%d 应被删除`, i)
		}
	}
	for i := 3; i < 6; i++ {
		if !Exists(fmt.Sprintf(`task-%d`, i), `app`) {
			t.Fatalf(`最新的 task-%d 应保留`, i)
		}
	}
	// 未超上限时轮转是空操作
	SetMaxFiles(10)
	if removed := Rotate(); removed != 0 {
		t.Fatalf(`未超上限不应删除，实际 %d`, removed)
	}
}

// TestRotateIgnoresNonTaskFiles 目录里的非 .task 文件不参与计数，也不会被删
func TestRotateIgnoresNonTaskFiles(t *testing.T) {
	dir := newTestDir(t)
	SetMaxFiles(1)
	other := filepath.Join(dir, `keep-me.txt`)
	if err := os.WriteFile(other, []byte(`x`), 0o600); err != nil {
		t.Fatalf(`写入其它文件失败: %v`, err)
	}
	for i := 0; i < 3; i++ {
		if _, err := Write(fmt.Sprintf(`t-%d`, i), `app`, `x`); err != nil {
			t.Fatalf(`写入失败: %v`, err)
		}
	}
	Rotate()
	if _, err := os.Stat(other); err != nil {
		t.Fatal(`非 .task 文件不应被轮转删除`)
	}
	if Count() != 1 {
		t.Fatalf(`应只保留 1 份任务日志，实际 %d`, Count())
	}
}
