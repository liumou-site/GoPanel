package upstream

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

const (
	node1Uuid = `0192d3e4-0000-7000-8000-000000000001`
	node2Uuid = `0192d3e4-0000-7000-8000-000000000002`
)

// 构造检测前的落库状态
func preUp(online enum.Online, lastCheckAt uint) *upstreamdata.Upstream {
	return &upstreamdata.Upstream{Id: 1, Name: `web`, Protocol: `http`, Online: online, LastCheckAt: lastCheckAt}
}

func preNode(nodeUuid string, online enum.Online, lastCheckAt uint) *upstreamdata.Node {
	return &upstreamdata.Node{Uuid: nodeUuid, Name: `node`, Address: `127.0.0.1`, Port: 80, Status: enum.Enabled, Online: online, LastCheckAt: lastCheckAt}
}

func checkNode(nodeUuid string, online enum.Online, errMsg string) NodeCheckResult {
	return NodeCheckResult{NodeUuid: nodeUuid, Name: `node`, Dial: `127.0.0.1`, Online: online, Error: errMsg}
}

// TestBuildUpstreamAlert 通知策略：状态变化才发、首次检测建基线、组级优先于节点级
func TestBuildUpstreamAlert(t *testing.T) {
	// 首次检测（从未检测过）：只建基线不发通知
	first := buildUpstreamAlert(preUp(enum.OnlineOff, 0), &UpstreamCheckResult{Online: enum.OnlineOff},
		[]*upstreamdata.Node{preNode(node1Uuid, enum.OnlineOff, 0)})
	if first.ok {
		t.Errorf("首次检测应只建立基线不发通知: %+v", first)
	}

	// 组整体 在线→离线：error 级
	groupOff := buildUpstreamAlert(preUp(enum.OnlineOn, 1000),
		&UpstreamCheckResult{Online: enum.OnlineOff, Nodes: []NodeCheckResult{checkNode(node1Uuid, enum.OnlineOff, `connection refused`)}},
		[]*upstreamdata.Node{preNode(node1Uuid, enum.OnlineOn, 1000)})
	if !groupOff.ok || strings.Compare(groupOff.level, `error`) != 0 || !strings.Contains(groupOff.title, `上游离线`) {
		t.Errorf("组整体离线应为 error 通知: %+v", groupOff)
	}
	if !strings.Contains(groupOff.content, `connection refused`) {
		t.Errorf("组离线通知应包含节点失败原因: %+v", groupOff)
	}

	// 组整体 离线→上线：info 级恢复
	groupOn := buildUpstreamAlert(preUp(`off`, 1000),
		&UpstreamCheckResult{Online: `on`, Nodes: []NodeCheckResult{checkNode(node1Uuid, `on`, ``)}},
		[]*upstreamdata.Node{preNode(node1Uuid, `off`, 1000)})
	if !groupOn.ok || strings.Compare(groupOn.level, `info`) != 0 || !strings.Contains(groupOn.title, `上游恢复`) {
		t.Errorf("组整体恢复应为 info 通知: %+v", groupOn)
	}

	// 组仍在线但节点降级：warn 级
	nodeOff := buildUpstreamAlert(preUp(`on`, 1000),
		&UpstreamCheckResult{Online: `on`, Nodes: []NodeCheckResult{checkNode(node1Uuid, `off`, `timeout`), checkNode(node2Uuid, `on`, ``)}},
		[]*upstreamdata.Node{preNode(node1Uuid, `on`, 1000), preNode(node2Uuid, `on`, 1000)})
	if !nodeOff.ok || strings.Compare(nodeOff.level, `warn`) != 0 || !strings.Contains(nodeOff.title, `节点离线`) {
		t.Errorf("节点降级应为 warn 通知: %+v", nodeOff)
	}

	// 组状态与节点状态均无变化：不发
	quiet := buildUpstreamAlert(preUp(`on`, 1000),
		&UpstreamCheckResult{Online: `on`, Nodes: []NodeCheckResult{checkNode(node1Uuid, `on`, ``)}},
		[]*upstreamdata.Node{preNode(node1Uuid, `on`, 1000)})
	if quiet.ok {
		t.Errorf("无状态变化不应发通知: %+v", quiet)
	}

	// 跳过未探测的节点（online 为空）不触发通知
	skipped := buildUpstreamAlert(preUp(`on`, 1000),
		&UpstreamCheckResult{Online: `on`, Nodes: []NodeCheckResult{checkNode(node1Uuid, `on`, ``), checkNode(node2Uuid, ``, `该地址形式暂不支持探测`)}},
		[]*upstreamdata.Node{preNode(node1Uuid, `on`, 1000), preNode(node2Uuid, `off`, 0)})
	if skipped.ok {
		t.Errorf("跳过探测不应视为状态变化: %+v", skipped)
	}
}
