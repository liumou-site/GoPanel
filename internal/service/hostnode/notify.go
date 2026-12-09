// notify.go 节点管理事件接入站内通知系统。
//
// 发布口径（与上游健康检测对齐，只报「状态变化」）：
//   - 新的接入申请 → warn（需要管理员审批，放着不管节点就接不进来）；
//   - 节点转为离线 → error（主节点上的资源入口随之失效）；
//   - 节点恢复在线 → info；
//   - 首次探测（此前从未检测过）只建立基线，不发通知——那一次的「离线」
//     未必是本次异常，可能是刚加进来还没联通过。
//
// 审批 / 拒绝、增删改节点属于管理员在本页面上的操作，结果已经在响应里，
// 不再重复推站内消息，避免「自己点的操作自己收通知」的噪音。
package hostnode

import (
	"strings"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
)

// publishNodeNotify 站内通知发布（包级变量供单测替换）。
// 节点标识随消息落库：多节点部署下前端据此显示节点标签；
// 接入申请发生在节点诞生之前，NodeUUID 为空、以申请主机名作标签。
var publishNodeNotify = func(in *notifydata.PublishNodeInput) {
	notifysvc.Svc.PublishNode(in)
}

// nodeAlert 一条待发布的节点通知（ok=false 表示无需通知）。
type nodeAlert struct {
	ok      bool   // 是否发布
	level   string // 通知级别（info / warn / error）
	title   string // 标题
	content string // 正文
}

// nodeDisplayName 节点展示名（名称为空时用地址，再退化为 uuid）。
func nodeDisplayName(node *hostnodedata.HostNode) string {
	switch {
	case node == nil:
		return `未知节点`
	case strings.Compare(node.Name, ``) != 0:
		return node.Name
	case strings.Compare(node.Address, ``) != 0:
		return node.Address
	default:
		return node.Uuid
	}
}

// nodeEndpoint 节点「名称（地址）」展示片段；地址为空时只给名称。
func nodeEndpoint(node *hostnodedata.HostNode) string {
	name := nodeDisplayName(node)
	if node == nil || strings.Compare(node.Address, ``) == 0 {
		return name
	}
	return name + `（` + node.Address + `）`
}

// buildNodeStatusAlert 状态翻转构造通知（纯函数，便于单测）。
//
// 入参 node 为**探测前**的落库状态；status 为本次探测结论。
func buildNodeStatusAlert(node *hostnodedata.HostNode, status, reason string) nodeAlert {
	if node == nil {
		return nodeAlert{}
	}
	// 首次检测只建立基线：此前从未探测过，「离线」不代表刚刚掉线
	if node.LastCheckAt == 0 {
		return nodeAlert{}
	}
	switch status {
	case hostnodedata.StatusOffline:
		detail := `节点 ` + nodeEndpoint(node) + ` 已离线`
		if strings.Compare(reason, ``) != 0 {
			detail += `：` + reason
		}
		detail += `。该节点上的资源暂时无法经主节点管理。`
		return nodeAlert{
			ok: true, level: notifydata.LevelError,
			title:   `节点离线：` + nodeDisplayName(node),
			content: detail,
		}
	case hostnodedata.StatusOnline:
		return nodeAlert{
			ok: true, level: notifydata.LevelInfo,
			title:   `节点恢复：` + nodeDisplayName(node),
			content: `节点 ` + nodeEndpoint(node) + ` 已恢复在线，资源入口已可用。`,
		}
	}
	return nodeAlert{}
}

// notifyNodeStatus 状态翻转时发布站内通知（周期巡检 probeAndLog 调用）。
func notifyNodeStatus(node *hostnodedata.HostNode, status, reason string) {
	alert := buildNodeStatusAlert(node, status, reason)
	if alert.ok {
		publishNodeNotify(&notifydata.PublishNodeInput{
			Level:    alert.level,
			NodeUUID: node.Uuid,
			NodeName: nodeDisplayName(node),
			Title:    alert.title,
			Content:  alert.content,
		})
	}
}

// notifyNodeApply 新的接入申请待审批时发布通知。
func notifyNodeApply(m *hostnodedata.NodeApply) {
	if m == nil {
		return
	}
	hostname := m.Hostname
	if strings.Compare(hostname, ``) == 0 {
		hostname = `未知主机`
	}
	content := `节点 ` + hostname
	if strings.Compare(m.Address, ``) != 0 {
		content += `（` + m.Address + `）`
	}
	content += ` 提交了接入申请，请到「主机节点 → 待审批接入申请」处理。`
	// 申请阶段节点还没有 UUID，标签用主机名；审批通过后的节点事件才带 UUID
	publishNodeNotify(&notifydata.PublishNodeInput{
		Level:    notifydata.LevelWarn,
		NodeName: hostname,
		Title:    `节点接入申请：` + hostname,
		Content:  content,
	})
}
