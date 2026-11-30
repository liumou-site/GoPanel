package tasklog

import (
	"testing"
)

func TestReadFromIncremental(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir(``) })
	id, typ := `task-1`, `docker`
	if _, err := Write(id, typ, "line-1\n"); err != nil {
		t.Fatal(err)
	}
	first := ReadFrom(id, typ, 0)
	if first.Content != "line-1\n" || first.Size == 0 || first.Reset {
		t.Fatalf("首次读取异常: %+v", first)
	}
	if _, err := Write(id, typ, "line-2\n"); err != nil {
		t.Fatal(err)
	}
	next := ReadFrom(id, typ, first.Offset)
	if next.Content != "line-2\n" || next.Offset <= first.Offset {
		t.Fatalf("增量读取异常: %+v", next)
	}
	if _, err := Write(id, typ, "line-3\n"); err != nil {
		t.Fatal(err)
	}
	none := ReadFrom(id, typ, next.Offset)
	if none.Content != "line-3\n" {
		t.Fatalf("第三段读取异常: %+v", none)
	}
	// 文件被截断：客户端 offset 超过 size，必须从头读并标记 reset
	if _, err := Write(id, typ, "x\n"); err != nil {
		t.Fatal(err)
	}
	reset := ReadFrom(id, typ, none.Offset+1000)
	if !reset.Reset || reset.Content == `` {
		t.Fatalf("越界 offset 应重置并返回内容: %+v", reset)
	}
}

func TestReadFromMissingFile(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir(``) })
	if got := ReadFrom(`missing`, `docker`, 0); got.Content != `` || got.Size != 0 {
		t.Fatalf("缺失文件应返回空 chunk: %+v", got)
	}
}
