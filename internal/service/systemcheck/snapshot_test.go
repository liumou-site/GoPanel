// snapshot_test.go 体检快照落盘与读取：首页默认展示上一次结果，靠的就是它。
package systemcheck

import (
	"os"
	"path/filepath"
	"testing"
)

// useTempSnapshot 把快照指向临时文件并清空进程内缓存（测试隔离）。
func useTempSnapshot(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), `system-check.json`)
	previous := snapshotPath
	resetSnapshot(path)
	t.Cleanup(func() { resetSnapshot(previous) })
	return path
}

func sampleSummary() *NodeSummary {
	return &NodeSummary{
		Total: 1, Available: 1, AvgScore: 92, MinScore: 92, MinNode: `本机`,
		Grade: `good`, CollectedAt: 1763300000,
		Items: []*NodeCheck{{
			Name: `本机`, Kind: NodeKindLocal, Status: true,
			Report: &Report{Hostname: `demo`, Error: 1, Warning: 2},
		}},
	}
}

func TestLoadSnapshotMissing(t *testing.T) {
	useTempSnapshot(t)
	if got := loadSnapshot(); got != nil {
		t.Fatalf(`无快照文件时应返回 nil，实际 %+v`, got)
	}
}

func TestSaveAndLoadSnapshot(t *testing.T) {
	path := useTempSnapshot(t)
	summary := sampleSummary()
	saveSnapshot(summary)
	// 模拟重启：清掉进程内缓存后从磁盘读
	resetSnapshot(path)
	got := loadSnapshot()
	if got == nil {
		t.Fatal(`快照应能读回`)
	}
	if got.CollectedAt != summary.CollectedAt || got.AvgScore != 92 || len(got.Items) != 1 {
		t.Fatalf(`快照内容不符: %+v`, got)
	}
}

func TestSaveSnapshotUpdatesCache(t *testing.T) {
	useTempSnapshot(t)
	summary := sampleSummary()
	saveSnapshot(summary)
	if got := loadSnapshot(); got != summary {
		t.Fatalf(`保存后应立即可读（内存缓存），实际 %+v`, got)
	}
}

func TestSaveSnapshotSkipsEmpty(t *testing.T) {
	path := useTempSnapshot(t)
	saveSnapshot(&NodeSummary{Total: 2, Available: 0})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf(`一台都没采到时不应落盘，实际 err=%v`, err)
	}
}

func TestLoadSnapshotIgnoresBrokenFile(t *testing.T) {
	path := useTempSnapshot(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf(`建目录失败: %v`, err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1,`), 0o600); err != nil {
		t.Fatalf(`写坏文件失败: %v`, err)
	}
	if got := loadSnapshot(); got != nil {
		t.Fatalf(`损坏的快照应被忽略，实际 %+v`, got)
	}
}

func TestLoadSnapshotIgnoresOtherVersion(t *testing.T) {
	path := useTempSnapshot(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf(`建目录失败: %v`, err)
	}
	raw := []byte(`{"version":99,"summary":{"total":1,"available":1}}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf(`写文件失败: %v`, err)
	}
	if got := loadSnapshot(); got != nil {
		t.Fatalf(`版本不符的快照应被忽略，实际 %+v`, got)
	}
}
