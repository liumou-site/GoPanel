// forward_monitor.go 源端口状态的后台定时检测。
//
// 为什么需要后台循环：socat 进程 / systemd unit 活着不代表源端口还在监听
// （端口可能被其他服务抢占、socat 可能反复崩溃重启），而列表页不能为了
// 这一列每次请求都把 /proc/net + /proc/*/fd 全扫一遍。检测结果按规则 uuid
// 缓存在内存里，列表读缓存，后台按周期刷新。
//
// 单例服务（ForwardSvc）在面板启动时调用一次 StartPortMonitor，agent 侧
// 资源路由不调用，避免子节点上跑出多份循环。
package firewall

import (
	"strings"
	"sync"
	"time"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// forwardPortInterval 源端口状态检测周期（与列表自动刷新节奏大致对齐）。
const forwardPortInterval = 30 * time.Second

// portProbeState 单条规则的源端口检测结果。
type portProbeState struct {
	Status    string // listening / idle / conflict / unbound
	Occupant  string // 占用者描述（仅 conflict 时填写）
	CheckedAt int64  // 检测时刻（Unix 秒）
}

// portProbeCache 源端口检测结果缓存（规则 uuid → 最近一次结果）。
type portProbeCache struct {
	mu     sync.RWMutex
	states map[string]portProbeState
}

// get 读取某条规则的检测结果。
func (c *portProbeCache) get(uuid string) (portProbeState, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	state, ok := c.states[uuid]
	return state, ok
}

// has 是否已有检测结果（列表首次加载据此决定要不要立即补测）。
func (c *portProbeCache) has(uuid string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.states[uuid]
	return ok
}

// put 写入检测结果。
func (c *portProbeCache) put(uuid string, state portProbeState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.states == nil {
		c.states = make(map[string]portProbeState)
	}
	c.states[uuid] = state
}

// drop 删除某条规则的检测结果（规则被删除时清理，避免缓存只增不减）。
func (c *portProbeCache) drop(uuid string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.states, uuid)
}

// StartPortMonitor 启动源端口状态后台检测（非阻塞，面板启动时调用一次）。
func (s *ForwardService) StartPortMonitor() {
	go func() {
		// 先测一轮：首个页面请求就能看到源端口状态，不必等一个周期
		s.refreshPortStates()
		ticker := time.NewTicker(forwardPortInterval)
		defer ticker.Stop()
		for range ticker.C {
			s.refreshPortStates()
		}
	}()
}

// refreshPortStates 全量重测一次并写入缓存。
func (s *ForwardService) refreshPortStates() {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.repoLocked().List()
	if err != nil {
		logger.Warn(`源端口状态检测失败：读取转发规则出错`, zap.Error(err))
		return
	}
	s.probePortStatesLocked(rows, true)
}

// ensurePortStatesLocked 补齐缓存缺失的规则（列表请求的兜底，调用方已持有 s.mu）。
func (s *ForwardService) ensurePortStatesLocked(rows []*firewalldata.PortForwardRecord) {
	for _, m := range rows {
		if s.portStates.has(m.Uuid) {
			continue
		}
		s.probePortStatesLocked(rows, false)
		return
	}
}

// probePortStatesLocked 检测一批规则的源端口状态并写缓存。
//
// 调用方须持有 s.mu：运行态探测（systemctl / 进程存活）与启停操作必须串行，
// 否则可能读到「刚被停掉但缓存里还在跑」的中间状态。
// refreshAll=false 时只补测缓存缺失的规则。
func (s *ForwardService) probePortStatesLocked(
	rows []*firewalldata.PortForwardRecord,
	refreshAll bool,
) {
	bindings := scanPortBindings()
	now := time.Now().Unix()
	for _, m := range rows {
		if !refreshAll && s.portStates.has(m.Uuid) {
			continue
		}
		running := s.ruleRunning(m)
		occupant, occupied := bindings.occupant(m.Protocol, m.SrcPort)
		state := portProbeState{
			Status:    classifySrcPort(running, occupant, occupied),
			CheckedAt: now,
		}
		if strings.Compare(state.Status, firewalldata.SrcPortConflict) == 0 {
			state.Occupant = occupant
		}
		s.portStates.put(m.Uuid, state)
	}
}
