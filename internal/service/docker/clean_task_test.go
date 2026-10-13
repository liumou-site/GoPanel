package docker

import (
	"strings"
	"testing"
)

// TestCleanImageSummary 结果文案：删除数、释放空间与失败数
func TestCleanImageSummary(t *testing.T) {
	got := cleanImageSummary(CleanResult{Deleted: 3}, 25300480)
	if !strings.Contains(got, `删除 3 个`) || !strings.Contains(got, `24.1MB`) || strings.Contains(got, `失败`) {
		t.Fatalf(`汇总文案不符: %q`, got)
	}
	got = cleanImageSummary(CleanResult{Deleted: 1, Failed: 2}, 1024)
	if !strings.Contains(got, `失败 2 个`) {
		t.Fatalf(`应带失败数: %q`, got)
	}
}

// TestCleanInfraSummary 容器/网络不计释放空间，卷才给出字节数
func TestCleanInfraSummary(t *testing.T) {
	vol := cleanInfraSummary(CleanKindVolume, InfraCleanResult{Deleted: 2}, 1048576)
	if !strings.Contains(vol, `释放 1.0MB`) {
		t.Fatalf(`卷清理应带释放空间: %q`, vol)
	}
	net := cleanInfraSummary(CleanKindNetwork, InfraCleanResult{Deleted: 2}, 1048576)
	if strings.Contains(net, `释放`) {
		t.Fatalf(`网络清理不应报释放空间: %q`, net)
	}
	if !strings.Contains(net, `删除 2 个网络`) {
		t.Fatalf(`网络清理文案不符: %q`, net)
	}
}

// TestCleanKindLabel 类型中文名
func TestCleanKindLabel(t *testing.T) {
	cases := map[string]string{
		CleanKindContainer: `容器`,
		CleanKindNetwork:   `网络`,
		CleanKindVolume:    `卷`,
		`unknown`:          `资源`,
	}
	for in, want := range cases {
		if got := cleanKindLabel(in); got != want {
			t.Errorf(`cleanKindLabel(%q) = %q, want %q`, in, got, want)
		}
	}
}

// TestCleanModeLabel 清理模式中文名
func TestCleanModeLabel(t *testing.T) {
	if got := cleanModeLabel(ImageCleanUntagged); got != `未标签` {
		t.Fatalf(`untagged = %q`, got)
	}
	if got := cleanModeLabel(ImageCleanUnused); got != `未使用` {
		t.Fatalf(`unused = %q`, got)
	}
}

// TestTagSummary 无标签兜底为 <none>
func TestTagSummary(t *testing.T) {
	if got := tagSummary(nil); got != `<none>` {
		t.Fatalf(`无标签应为 <none>: %q`, got)
	}
	if got := tagSummary([]string{`nginx:1.27`, `nginx:latest`}); got != `nginx:1.27` {
		t.Fatalf(`应取首个标签: %q`, got)
	}
}
