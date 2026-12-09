package file

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zip_download_test.go 打包下载测试：目录递归、条目错误跳过、全失败报错。

func writeTree(t *testing.T) []Resolved {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, `a.txt`), []byte(`hello`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, `sub`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, `sub`, `b.txt`), []byte(`world`), 0o644); err != nil {
		t.Fatal(err)
	}
	return []Resolved{
		{Rel: `a.txt`, Abs: filepath.Join(dir, `a.txt`)},
		{Rel: `sub`, Abs: filepath.Join(dir, `sub`)},
		{Rel: `missing`, Abs: filepath.Join(dir, `missing`)},
	}
}

func TestWriteArchiveRoundtrip(t *testing.T) {
	items := writeTree(t)
	s := New()
	var buf bytes.Buffer
	if err := s.WriteArchive(&buf, items); err != nil {
		t.Fatalf("打包失败: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip 读取失败: %v", err)
	}
	names := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var sb bytes.Buffer
		if _, err := sb.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
		names[f.Name] = sb.String()
	}
	// 单文件直接打包；目录递归含子文件；不存在条目跳过不中断
	if strings.Compare(names[`a.txt`], `hello`) != 0 || strings.Compare(names[`sub/b.txt`], `world`) != 0 {
		t.Fatalf("打包内容不符: %#v", names)
	}
}

func TestWriteArchiveAllMissing(t *testing.T) {
	s := New()
	var buf bytes.Buffer
	items := []Resolved{{Rel: `gone`, Abs: filepath.Join(t.TempDir(), `gone`)}}
	if err := s.WriteArchive(&buf, items); err == nil {
		t.Fatal("全部条目缺失时应返回错误")
	}
}

func TestWriteArchiveEmpty(t *testing.T) {
	s := New()
	var buf bytes.Buffer
	if err := s.WriteArchive(&buf, nil); err != nil {
		t.Fatalf("空列表应成功产出空包: %v", err)
	}
}
