package hostnode

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	hostnoderepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/hostnode"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// TestBucketWidth 桶宽规则：不小于采样间隔，且为采样间隔的整数倍。
//
// 取整数倍是为了让每个桶的样本数稳定（否则同一采样点会跨桶分布，
// 相邻桶在 1 与 2 个样本之间抖动，均值权重不均）。
func TestBucketWidth(t *testing.T) {
	cases := []struct {
		span int64
		want int64
	}{
		{-1, 60},                 // 非法区间：退回采样间隔
		{0, 60},                  // 同上
		{3600, 60},               // 1h → 60 桶
		{6 * 3600, 120},          // 6h → 108 桶
		{24 * 3600, 360},         // 24h → 240 桶
		{7 * 24 * 3600, 42 * 60}, // 7d → 240 桶
	}
	for _, tc := range cases {
		if got := bucketWidth(tc.span); got != tc.want {
			t.Errorf("bucketWidth(%d) = %d, want %d", tc.span, got, tc.want)
		}
	}
}

// TestAggregateMetrics 聚合正确性：桶内取均值，速率用相邻桶末尾累计值差分。
func TestAggregateMetrics(t *testing.T) {
	base := int64(1700000000)
	from := uint(base)
	to := uint(base + 180)
	rows := []*hostnodedata.NodeMetric{
		{CollectedAt: uint(base), CPUPercent: 10, MemPercent: 20, DiskPercent: 30, Load1Pct: 40, NetReceived: 1000, NetSent: 600},
		{CollectedAt: uint(base + 60), CPUPercent: 30, MemPercent: 22, DiskPercent: 32, Load1Pct: 42, NetReceived: 7000, NetSent: 3600},
		{CollectedAt: uint(base + 120), CPUPercent: 50, MemPercent: 24, DiskPercent: 34, Load1Pct: 44, NetReceived: 13000, NetSent: 6600},
	}
	points, width := aggregateMetrics(rows, from, to)
	if width != 60 {
		t.Fatalf("桶宽应为 60，实际 %d", width)
	}
	if len(points) != 3 {
		t.Fatalf("应有 3 个桶，实际 %d", len(points))
	}
	if points[0].CPUPercent != 10 || points[2].CPUPercent != 50 {
		t.Fatalf("桶内均值错误：%v", points)
	}
	// 1000 → 7000，间隔 60 秒 → 100 B/s
	if points[1].NetRxRate != 100 {
		t.Fatalf("接收速率应为 100 B/s，实际 %v", points[1].NetRxRate)
	}
	// 3600 → 6600，间隔 60 秒 → 50 B/s
	if points[2].NetTxRate != 50 {
		t.Fatalf("发送速率应为 50 B/s，实际 %v", points[2].NetTxRate)
	}
	// 第一个桶没有前一个桶可差分，速率必须为 0（不能凭空造值）
	if points[0].NetRxRate != 0 || points[0].NetTxRate != 0 {
		t.Fatalf("首个桶不应有速率：%v", points[0])
	}
}

// TestAggregateMetricsCounterReset 计数器回绕（节点重启）时不产出负速率。
func TestAggregateMetricsCounterReset(t *testing.T) {
	base := int64(1700000000)
	rows := []*hostnodedata.NodeMetric{
		{CollectedAt: uint(base), NetReceived: 900000, NetSent: 900000},
		{CollectedAt: uint(base + 60), NetReceived: 10, NetSent: 20}, // 重启后归零
	}
	points, _ := aggregateMetrics(rows, uint(base), uint(base+60))
	if points[1].NetRxRate != 0 || points[1].NetTxRate != 0 {
		t.Fatalf("计数器回绕应记 0 速率，实际 %v", points[1])
	}
}

// TestAggregateMetricsEmpty 无样本时返回空曲线而不是报错。
func TestAggregateMetricsEmpty(t *testing.T) {
	points, width := aggregateMetrics(nil, 100, 200)
	if len(points) != 0 || width <= 0 {
		t.Fatalf("空样本应返回空曲线与合法桶宽，实际 %d / %d", len(points), width)
	}
}

// TestAggregateMetricsClampsBucketCenter 桶中心不越过查询右界。
//
// 否则样本时间恰好落在窗口右边界时，最后一个桶的中心会跑到 to 之后，
// 图表横轴末尾出现「未来时间」。
func TestAggregateMetricsClampsBucketCenter(t *testing.T) {
	base := int64(1700000000)
	to := uint(base + 10)
	rows := []*hostnodedata.NodeMetric{{CollectedAt: uint(base), CPUPercent: 1}}
	points, width := aggregateMetrics(rows, uint(base), to)
	if len(points) != 1 {
		t.Fatalf("应聚合出 1 个点，实际 %d", len(points))
	}
	if points[0].At > int64(to) {
		t.Fatalf("桶中心不应越过 to：%d > %d（桶宽 %d）", points[0].At, to, width)
	}
}

// TestHistoryAndPurge 历史查询与保留清理（真实库）。
func TestHistoryAndPurge(t *testing.T) {
	svc, repo := newMetricTestService(t)

	node := &hostnodedata.HostNode{Name: "n1", Address: "http://127.0.0.1:1", ApiKey: "enc"}
	node.ApplyDefaults()
	if err := repo.Create(node); err != nil {
		t.Fatalf("建节点失败: %v", err)
	}

	now := time.Now()
	rows := []*hostnodedata.NodeMetric{
		{NodeUuid: node.Uuid, CollectedAt: uint(now.Add(-3 * time.Minute).Unix()), CPUPercent: 10},
		{NodeUuid: node.Uuid, CollectedAt: uint(now.Add(-2 * time.Minute).Unix()), CPUPercent: 20},
		{NodeUuid: node.Uuid, CollectedAt: uint(now.Add(-time.Minute).Unix()), CPUPercent: 30},
		// 超期样本：应被 purge 清掉，也不该出现在 1h 查询结果里（它早于窗口）
		{NodeUuid: node.Uuid, CollectedAt: uint(now.Add(-hostnodedata.MetricRetention() - time.Hour).Unix()), CPUPercent: 99},
	}
	if err := repo.SaveMetrics(rows); err != nil {
		t.Fatalf("写入样本失败: %v", err)
	}

	series, err := svc.History(node.Uuid, "")
	if err != nil {
		t.Fatalf("查询历史失败: %v", err)
	}
	if series.Range != hostnodedata.DefaultMetricRange {
		t.Fatalf("空区间应归一化为缺省值 %q，实际 %q", hostnodedata.DefaultMetricRange, series.Range)
	}
	if series.SampleCount != 3 {
		t.Fatalf("1h 窗口内应有 3 个样本，实际 %d", series.SampleCount)
	}
	if len(series.Points) == 0 {
		t.Fatal("应至少聚合出一个曲线点")
	}
	for _, point := range series.Points {
		if point.CPUPercent > 90 {
			t.Fatalf("超期样本不应进入结果：%v", point)
		}
	}
	if series.RetentionSec != int64(hostnodedata.MetricRetention().Seconds()) {
		t.Fatalf("保留窗口回传错误: %d", series.RetentionSec)
	}

	// 非法区间：不静默回退（前端横轴标签会与选择项对不上）
	if _, err := svc.History(node.Uuid, "3h"); !errors.Is(err, berrors.ErrInvalidInput) {
		t.Fatalf("非法区间应报 ErrInvalidInput，实际 %v", err)
	}
	// 不存在的节点
	if _, err := svc.History("no-such-uuid", "1h"); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf("不存在的节点应报 ErrNotFound，实际 %v", err)
	}

	// 清理：只剩 3 个窗口内样本
	svc.purgeMetrics()
	dropped, err := repo.DeleteMetricsBefore(uint(now.Add(-time.Hour).Unix()))
	if err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	if dropped != 0 {
		t.Fatalf("purge 后不应还有超期样本，实际再删 %d 行", dropped)
	}

	// 删除节点应连带清掉其样本，避免残留幽灵曲线
	if err := svc.Delete(node.Uuid); err != nil {
		t.Fatalf("删除节点失败: %v", err)
	}
	left, err := repo.ListMetrics(node.Uuid, 0, uint(now.Unix())+60)
	if err != nil {
		t.Fatalf("查询残留样本失败: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("删除节点后应无残留样本，实际 %d 行", len(left))
	}
}

// newMetricTestService 起一个带独立临时库的服务实例，并返回仓储。
func newMetricTestService(t *testing.T) (*Service, *hostnoderepo.Repo) {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "metric.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return New(), hostnoderepo.New()
}
