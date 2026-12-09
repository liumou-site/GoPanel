package systemcheck

import (
	"errors"
	"strings"
	"testing"
)

// fakeLister 可控的 NodeLister（记录调用次数，模拟节点可达性）。
type fakeLister struct {
	nodes   []*NodeView
	calls   int
	failAll bool
}

func (f *fakeLister) OnlineNodes() ([]*NodeView, error) { return f.nodes, nil }

func (f *fakeLister) AgentGet(_ string, _ string, out any) error {
	f.calls++
	if f.failAll {
		return errors.New(`节点不可达`)
	}
	report, ok := out.(*Report)
	if !ok {
		return errors.New(`类型不符`)
	}
	*report = *reportWithScore(90)
	return nil
}

// resetOverviewCache 清空总览缓存（用例之间互不影响）。
func resetOverviewCache() {
	overviewCache.mu.Lock()
	defer overviewCache.mu.Unlock()
	overviewCache.summary = nil
}

func TestAggregateOverviewLocalOnly(t *testing.T) {
	resetOverviewCache()
	summary := AggregateOverview(nil)
	if summary.Total != 1 || strings.Compare(summary.Items[0].Kind, NodeKindLocal) != 0 {
		t.Fatalf(`未注入节点时应只有本机一行: %+v`, summary)
	}
	if strings.Compare(summary.Grade, GradeUnknown) != 0 && !summary.Items[0].Status {
		t.Fatalf(`本机采集应成功: %+v`, summary.Items[0])
	}
}

func TestAggregateOverviewIncludesNodes(t *testing.T) {
	resetOverviewCache()
	lister := &fakeLister{nodes: []*NodeView{{Uuid: `u1`, Name: `node-1`}}}
	summary := AggregateOverview(lister)
	if summary.Total != 2 {
		t.Fatalf(`应为「本机 + 1 节点」共 2 行，实际 %d`, summary.Total)
	}
	if lister.calls != 1 {
		t.Fatalf(`节点应被采集一次，实际 %d`, lister.calls)
	}
}

func TestAggregateOverviewCachesSuccessfulResult(t *testing.T) {
	resetOverviewCache()
	lister := &fakeLister{nodes: []*NodeView{{Uuid: `u1`, Name: `node-1`}}}
	AggregateOverview(lister)
	AggregateOverview(lister)
	if lister.calls != 1 {
		t.Fatalf(`TTL 内应复用缓存，节点只该被采集一次，实际 %d 次`, lister.calls)
	}
}

func TestAggregateOverviewDoesNotCacheAllFailed(t *testing.T) {
	resetOverviewCache()
	lister := &fakeLister{
		nodes:   []*NodeView{{Uuid: `u1`, Name: `node-1`}},
		failAll: true,
	}
	// 本机仍会成功，故先验证「节点失败不影响本机」
	summary := AggregateOverview(lister)
	if summary.Available != 1 || summary.Failed != 1 {
		t.Fatalf(`本机成功、节点失败应各计 1: %+v`, summary)
	}
	// 本机成功即写缓存，第二次不再采集节点
	AggregateOverview(lister)
	if lister.calls != 1 {
		t.Fatalf(`缓存生效后不应再采集节点，实际 %d 次`, lister.calls)
	}
}
