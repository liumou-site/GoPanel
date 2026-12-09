package statisticsapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// TestAssetsSource 启动自检里的资源来源判定：磁盘优先、嵌入兜底、缺失要点名成 missing
func TestAssetsSource(t *testing.T) {
	t.Run(`磁盘产物优先`, func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, `index.html`), []byte(`<html></html>`), 0o600); err != nil {
			t.Fatalf("准备磁盘产物失败: %v", err)
		}
		if got := assetsSource(fstest.MapFS{`index.html`: {Data: []byte(`x`)}}, dir); strings.Compare(got, `disk:`+dir) != 0 {
			t.Fatalf("应优先报告磁盘产物，实际 %q", got)
		}
	})

	t.Run(`嵌入产物`, func(t *testing.T) {
		embedded := fstest.MapFS{`index.html`: {Data: []byte(`<html></html>`)}}
		if got := assetsSource(embedded, filepath.Join(t.TempDir(), `missing`)); strings.Compare(got, `embed`) != 0 {
			t.Fatalf("磁盘缺失时应回退嵌入产物，实际 %q", got)
		}
	})

	t.Run(`缺失`, func(t *testing.T) {
		if got := assetsSource(nil, ``); strings.Compare(got, `missing`) != 0 {
			t.Fatalf("无资源时应报告 missing，实际 %q", got)
		}
	})
}
