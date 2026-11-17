package statistics

import (
	"errors"
	"io/fs"
	"testing"
)

// TestAssetsFallback 校验统计站产物缺失时仍返回可用的只读文件系统，
// 且读取不存在的路径返回 fs.ErrNotExist（而不是 panic）。
func TestAssetsFallback(t *testing.T) {
	assets := Assets()
	if assets == nil {
		t.Fatal("Assets() 返回 nil")
	}
	if _, err := assets.Open("__missing__"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("读取不存在的路径应返回 fs.ErrNotExist，实际: %v", err)
	}
	if _, err := (emptyFS{}).Open("__missing__"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("emptyFS 应返回 fs.ErrNotExist，实际: %v", err)
	}
}
