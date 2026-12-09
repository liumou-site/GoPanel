// overview.go 体检总览的装配层：把「本机 + 受管节点」拼成一个可直接出图的摘要。
//
// 采集口径的唯一出口在节点上（节点侧 `/system/check` 与本机同一份代码），
// 本文件只负责：① 列出要体检的节点；② 并发拉取；③ 汇总成首页/体检页共用的
// NodeSummary。放在 service 层而不是各 handler 各写一遍，是为了让首页卡片与
// 体检页的多节点总览**只有一份实现**——两处各算一遍迟早数字对不上。
package systemcheck

import (
	"strings"
	"sync"
	"time"
)

// NodeLister 受管节点清单能力（由 hostnode 服务注入，本包不依赖其内部结构）。
type NodeLister interface {
	// OnlineNodes 全部在线节点（离线节点不发起调用：必然超时，白等一轮）。
	OnlineNodes() ([]*NodeView, error)
	// AgentGet 带节点令牌 GET 节点 agent 接口，把信封里的 data 解到 out。
	AgentGet(uuid, path string, out any) error
}

// NodeView 节点清单里的最小信息（名称 + UUID）。
type NodeView struct {
	Uuid string
	Name string
}

// LocalName 本机在总览里的展示名。
const LocalName = `本机`

// overviewTTL 总览结果的缓存有效期。
//
// 为什么必须缓存：总览要为每台节点发一次 agent 请求，单次超时 10 秒（
// agentTimeout）。首页卡片一挂载就会取它，节点多且不通时一次采集能卡到
// 接近十秒——**首页不该被体检拖住**。本机报告本身已有 30 秒缓存，节点侧也应
// 同量级：体检是「分钟级变化」的东西，十几秒内重复看到同一份结果完全无害。
//
// 只缓存「成功采集」的结果：整轮全是失败时不缓存，否则一台刚恢复的节点
// 还要等过期才会出现在首页。
const overviewTTL = 15 * time.Second

// overviewCache 总览缓存（含并发去重：同一时刻多个请求只采一次）。
var overviewCache = struct {
	mu      sync.Mutex
	summary *NodeSummary
	at      time.Time
}{}

// CachedOverview 首页默认路径：返回上一次体检结果，不触发采集。
//
// 首页卡片只需要「一眼健康度」，每次进首页都重新 statfs 全部挂载点、逐节点发
// agent 请求既慢又没有意义。因此优先用快照（内存 → data/system-check.json）；
// 只有在从来没有成功结果时才真正采一轮并落盘，保证首屏不至于空白。
func CachedOverview(nodes NodeLister) *NodeSummary {
	if summary := loadSnapshot(); summary != nil {
		return summary
	}
	return RefreshOverview(nodes)
}

// RefreshOverview 强制重新采集并落盘（首页卡片「重新体检」）。
//
// 与 AggregateOverview 的区别：不看进程内 15 秒缓存——用户点了就真的采一轮。
func RefreshOverview(nodes NodeLister) *NodeSummary {
	overviewCache.mu.Lock()
	defer overviewCache.mu.Unlock()
	summary := aggregateOverviewLocked(nodes)
	cacheOverviewLocked(summary)
	saveSnapshot(summary)
	return summary
}

// AggregateOverview 汇总「本机 + 全部在线受管节点」的体检总览（体检页等直采入口）。
//
// nodes 为 nil（未注入多主机节点能力 / 单机部署）时只体检本机，
// 与「没有受管节点」的语义一致，不制造空节点行。
func AggregateOverview(nodes NodeLister) *NodeSummary {
	overviewCache.mu.Lock()
	defer overviewCache.mu.Unlock()
	if overviewCache.summary != nil && time.Since(overviewCache.at) < overviewTTL {
		return overviewCache.summary
	}
	summary := aggregateOverviewLocked(nodes)
	cacheOverviewLocked(summary)
	saveSnapshot(summary)
	return summary
}

// cacheOverviewLocked 写入进程内短缓存（调用方持锁）。
// 一台都没采到时不写：让恢复中的节点下一次请求就能被看到。
func cacheOverviewLocked(summary *NodeSummary) {
	if summary.Available > 0 {
		overviewCache.summary = summary
		overviewCache.at = time.Now()
	}
}

// aggregateOverviewLocked 真正执行采集（调用方持缓存锁）。
func aggregateOverviewLocked(nodes NodeLister) *NodeSummary {
	targets := []NodeTarget{{Name: LocalName, Kind: NodeKindLocal}}
	if nodes != nil {
		if list, err := nodes.OnlineNodes(); err == nil {
			for _, node := range list {
				targets = append(targets, NodeTarget{Uuid: node.Uuid, Name: node.Name, Kind: NodeKindNode})
			}
		}
		// 读节点清单失败只回落成「只有本机」：首页不该因为节点表查询失败而空白，
		// 本机结论本身与多主机能力无关。
	}
	return AggregateNodes(targets, func(target NodeTarget) (*Report, error) {
		if strings.Compare(target.Kind, NodeKindLocal) == 0 {
			return CachedReport(), nil
		}
		report := &Report{}
		if err := nodes.AgentGet(target.Uuid, `/system/check`, report); err != nil {
			return nil, err
		}
		return report, nil
	})
}
