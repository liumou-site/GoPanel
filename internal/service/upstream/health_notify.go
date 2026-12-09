// health_notify.go 上游健康异常与恢复的站内通知对接。
//
// 仅在「状态发生变化」时发布（与落库前状态对比）：持续离线不重复提醒、
// 持续在线不打扰；首次检测（此前从未检测过）只建立基线不发通知。
// 每次检测每个上游最多一条通知：组整体变化优先于节点级变化。
// 通知走站内消息系统（notify），异常为 error/warn、恢复为 info。
package upstream

import (
	"strconv"
	"strings"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"

	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
)

// publishHealthNotify 站内通知发布（包级变量供单测替换）。
var publishHealthNotify = func(level, title, content string) {
	notifysvc.Svc.Publish(level, title, content)
}

// upstreamAlert 一次检测构造出的待发布通知（ok=false 表示无状态变化，不发）。
type upstreamAlert struct {
	ok      bool   // 是否有状态变化需要通知
	level   string // 通知级别（info / warn / error）
	title   string // 通知标题
	content string // 通知正文（变化明细）
}

// buildUpstreamAlert 对比检测前后的状态构造通知（纯函数，便于单测）。
// up 与 nodes 为检测前的落库状态，result 为本次检测结论。
func buildUpstreamAlert(up *upstreamdata.Upstream, result *UpstreamCheckResult, nodes []*upstreamdata.Node) upstreamAlert {
	// 首次检测只建立基线：此前从未检测过，「离线」未必是本次异常
	if up.LastCheckAt == 0 {
		return upstreamAlert{}
	}
	pre := make(map[string]*upstreamdata.Node, len(nodes))
	for _, node := range nodes {
		pre[node.Uuid] = node
	}
	var offline, recovered []string
	for _, check := range result.Nodes {
		if strings.Compare(check.Online, ``) == 0 {
			continue // 跳过未探测的节点（地址形式不支持等）
		}
		node := pre[check.NodeUuid]
		if node == nil || node.LastCheckAt == 0 || strings.Compare(node.Online, check.Online) == 0 {
			continue
		}
		item := check.Name + `（` + check.Dial + `）`
		if strings.Compare(check.Online, `off`) == 0 {
			if strings.Compare(check.Error, ``) != 0 {
				item += `：` + check.Error
			}
			offline = append(offline, item)
		} else {
			recovered = append(recovered, item)
		}
	}
	// 组整体状态变化优先
	if strings.Compare(up.Online, result.Online) != 0 {
		onlineCount := 0
		for _, check := range result.Nodes {
			if strings.Compare(check.Online, `on`) == 0 {
				onlineCount++
			}
		}
		if strings.Compare(result.Online, `off`) == 0 {
			detail := strings.Join(offline, `；`)
			if strings.Compare(detail, ``) == 0 {
				detail = `全部启用节点探测失败`
			}
			return upstreamAlert{
				ok: true, level: notifydata.LevelError,
				title:   `上游离线：` + up.Name,
				content: `上游 ` + up.Name + ` 的全部启用节点均不可达，关联站点已无可用后端。` + detail,
			}
		}
		return upstreamAlert{
			ok: true, level: notifydata.LevelInfo,
			title: `上游恢复：` + up.Name,
			content: `上游 ` + up.Name + ` 恢复在线（` + strconv.Itoa(onlineCount) + `/` +
				strconv.Itoa(len(result.Nodes)) + ` 个节点在线）。`,
		}
	}
	// 组整体未变，节点级降级 / 恢复
	if len(offline) > 0 {
		return upstreamAlert{
			ok: true, level: notifydata.LevelWarn,
			title:   `上游节点离线：` + up.Name,
			content: `上游 ` + up.Name + ` 有节点转为离线（其余节点仍在服务，冗余下降）。` + strings.Join(offline, `；`),
		}
	}
	if len(recovered) > 0 {
		return upstreamAlert{
			ok: true, level: notifydata.LevelInfo,
			title:   `上游节点恢复：` + up.Name,
			content: `上游 ` + up.Name + ` 有节点恢复在线。` + strings.Join(recovered, `；`),
		}
	}
	return upstreamAlert{}
}

// notifyUpstreamHealth 状态有变化时发布站内通知（checkUpstreamNodes 落库后调用）。
func notifyUpstreamHealth(up *upstreamdata.Upstream, result *UpstreamCheckResult, nodes []*upstreamdata.Node) {
	alert := buildUpstreamAlert(up, result, nodes)
	if alert.ok {
		publishHealthNotify(alert.level, alert.title, alert.content)
	}
}
