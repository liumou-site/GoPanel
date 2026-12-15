package tasklog

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChunkJSONFieldIsLogs(t *testing.T) {
	raw, err := json.Marshal(Chunk{Content: "line-1\n", Offset: 7, Size: 7})
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `"logs":"line-1\n"`) {
		t.Fatalf("日志字段应序列化为 logs，实际 %s", text)
	}
	if strings.Contains(text, `"content"`) {
		t.Fatalf("不应再输出 content 字段，实际 %s", text)
	}
}

func TestReadFromIncremental(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir(``) })
	id, typ := `task-1`, `docker`
	if _, err := Write(id, typ, "line-1\n"); err != nil {
		t.Fatal(err)
	}
	first := ReadFrom(id, typ, 0)
	if strings.Compare(first.Content, "line-1\n") != 0 || first.Size == 0 || first.Reset {
		t.Fatalf("首次读取异常: %+v", first)
	}
	if _, err := Write(id, typ, "line-2\n"); err != nil {
		t.Fatal(err)
	}
	next := ReadFrom(id, typ, first.Offset)
	if strings.Compare(next.Content, "line-2\n") != 0 || next.Offset <= first.Offset {
		t.Fatalf("增量读取异常: %+v", next)
	}
	if _, err := Write(id, typ, "line-3\n"); err != nil {
		t.Fatal(err)
	}
	none := ReadFrom(id, typ, next.Offset)
	if strings.Compare(none.Content, "line-3\n") != 0 {
		t.Fatalf("第三段读取异常: %+v", none)
	}
	// 文件被截断：客户端 offset 超过 size，必须从头读并标记 reset
	if _, err := Write(id, typ, "x\n"); err != nil {
		t.Fatal(err)
	}
	reset := ReadFrom(id, typ, none.Offset+1000)
	if !reset.Reset || strings.Compare(reset.Content, ``) == 0 {
		t.Fatalf("越界 offset 应重置并返回内容: %+v", reset)
	}
}

func TestReadFromMissingFile(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir(``) })
	if got := ReadFrom(`missing`, `docker`, 0); strings.Compare(got.Content, ``) != 0 || got.Size != 0 {
		t.Fatalf("缺失文件应返回空 chunk: %+v", got)
	}
}
