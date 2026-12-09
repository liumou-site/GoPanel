package container

import (
	"strings"
	"testing"

	"github.com/moby/moby/api/types/image"
)

// TestCleanImageSummary 结果文案：删除数与**实际释放**（拿不到统计时不报数字）
func TestCleanImageSummary(t *testing.T) {
	got := cleanImageSummary(CleanResult{Deleted: 3}, 25300480, true)
	if !strings.Contains(got, `删除 3 个`) || !strings.Contains(got, `24.1MB`) || strings.Contains(got, `失败`) {
		t.Fatalf(`汇总文案不符: %q`, got)
	}
	got = cleanImageSummary(CleanResult{Deleted: 1, Failed: 2}, 1024, true)
	if !strings.Contains(got, `失败 2 个`) {
		t.Fatalf(`应带失败数: %q`, got)
	}
	// 统计不可用：明说无法统计，而不是回退去报镜像累计大小（ISSUE #140）
	got = cleanImageSummary(CleanResult{Deleted: 2}, 0, false)
	if !strings.Contains(got, `无法统计`) || strings.Contains(got, `释放 0B`) {
		t.Fatalf(`拿不到统计时应如实说明: %q`, got)
	}
	// 一个都没删掉时不必提「无法统计」（没有释放可言）
	if got = cleanImageSummary(CleanResult{Failed: 2}, 0, false); strings.Contains(got, `无法统计`) {
		t.Fatalf(`全失败时不该提释放: %q`, got)
	}
}

// TestCleanInfraSummary 容器/网络不计释放空间，卷给出实测字节数
func TestCleanInfraSummary(t *testing.T) {
	vol := cleanInfraSummary(CleanKindVolume, InfraCleanResult{Deleted: 2}, SpaceResult{Bytes: 1048576})
	if !strings.Contains(vol, `释放 1.0MB`) {
		t.Fatalf(`卷清理应带释放空间: %q`, vol)
	}
	// 卷的统计拿不到时也不报数字（0B 会被读成「一点没释放」）
	vol = cleanInfraSummary(CleanKindVolume, InfraCleanResult{Deleted: 2}, SpaceResult{Unknown: true})
	if !strings.Contains(vol, `无法统计`) {
		t.Fatalf(`卷统计不可用时应如实说明: %q`, vol)
	}
	net := cleanInfraSummary(CleanKindNetwork, InfraCleanResult{Deleted: 2}, SpaceResult{Bytes: 1048576})
	if strings.Contains(net, `释放`) {
		t.Fatalf(`网络清理不应报释放空间: %q`, net)
	}
	if !strings.Contains(net, `删除 2 个网络`) {
		t.Fatalf(`网络清理文案不符: %q`, net)
	}
}

// TestUniqueLayerBytes 独占层大小 = 累计大小 - 共享量（ISSUE #140 的核心口径）
func TestUniqueLayerBytes(t *testing.T) {
	cases := []struct {
		img  image.Summary
		want int64
	}{
		{image.Summary{Size: 100, SharedSize: 0}, 100},  // 本地唯一引用 → 整层独占
		{image.Summary{Size: 100, SharedSize: 40}, 60},  // 扣掉与其他镜像共享的 40
		{image.Summary{Size: 100, SharedSize: -1}, 100}, // 引擎没算共享量 → 按全独占计
		{image.Summary{Size: -1, SharedSize: -1}, 0},    // 拿不到大小 → 不计
		{image.Summary{Size: 100, SharedSize: 300}, 0},  // 共享量大于总量（口径漂移）→ 不为负
	}
	for _, c := range cases {
		if got := uniqueLayerBytes(&c.img); got != c.want {
			t.Errorf(`uniqueLayerBytes(size=%d, shared=%d) = %d, want %d`,
				c.img.Size, c.img.SharedSize, got, c.want)
		}
	}
}

// TestSpaceFreed 实际释放只认正差值（回滚 / 并发变化一律按不计）
func TestSpaceFreed(t *testing.T) {
	if freed, ok := spaceFreed(1000, 400); !ok || freed != 600 {
		t.Fatalf(`应为 600，得到 %d ok=%v`, freed, ok)
	}
	for _, c := range [][2]int64{{400, 400}, {400, 1000}} {
		if freed, ok := spaceFreed(c[0], c[1]); ok || freed != 0 {
			t.Errorf(`差值 %d→%d 不应报释放，得到 %d ok=%v`, c[0], c[1], freed, ok)
		}
	}
}

// TestSpaceMeasurable 只有镜像层与卷的释放量能由本地统计给出
func TestSpaceMeasurable(t *testing.T) {
	cases := map[string]bool{
		CleanKindImage:     true,
		CleanKindVolume:    true,
		CleanKindContainer: false,
		CleanKindNetwork:   false,
	}
	for kind, want := range cases {
		if got := spaceMeasurable(kind); got != want {
			t.Errorf(`spaceMeasurable(%q) = %v, want %v`, kind, got, want)
		}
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
		if got := cleanKindLabel(in); strings.Compare(got, want) != 0 {
			t.Errorf(`cleanKindLabel(%q) = %q, want %q`, in, got, want)
		}
	}
}

// TestCleanModeLabel 清理模式中文名
func TestCleanModeLabel(t *testing.T) {
	if got := cleanModeLabel(ImageCleanUntagged); strings.Compare(got, `未标签`) != 0 {
		t.Fatalf(`untagged = %q`, got)
	}
	if got := cleanModeLabel(ImageCleanUnused); strings.Compare(got, `未使用`) != 0 {
		t.Fatalf(`unused = %q`, got)
	}
}

// TestTagSummary 无标签兜底为 <none>
func TestTagSummary(t *testing.T) {
	if got := tagSummary(nil); strings.Compare(got, `<none>`) != 0 {
		t.Fatalf(`无标签应为 <none>: %q`, got)
	}
	if got := tagSummary([]string{`nginx:1.27`, `nginx:latest`}); strings.Compare(got, `nginx:1.27`) != 0 {
		t.Fatalf(`应取首个标签: %q`, got)
	}
}
