// checknodes.go 「节点清单」到体检总览的适配层。
//
// systemcheck 域定义了自己的 NodeLister 接口（只认「有哪些在线节点」与
// 「取某节点的 agent 路径」两件事），本文件负责把这套接口落到 hostnode 的
// 真实实现上。适配放 hostnode 侧而不是让 systemcheck 反向依赖 hostnode：
// 依赖方向保持「领域能力 → 通用汇总」，systemcheck 仍可单机独立使用。
package hostnode

import systemcheckdata "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"

// CheckNodeLister 返回一个供体检总览使用的 NodeLister 适配器。
func (s *Service) CheckNodeLister() systemcheckdata.NodeLister { return checkLister{s} }

// checkLister NodeLister 的 hostnode 实现。
type checkLister struct{ svc *Service }

// OnlineNodes 在线节点清单（体检只关心「哪台能连上」）。
func (l checkLister) OnlineNodes() ([]*systemcheckdata.NodeView, error) {
	views, err := l.svc.OnlineNodes()
	if err != nil {
		return nil, err
	}
	out := make([]*systemcheckdata.NodeView, 0, len(views))
	for _, view := range views {
		out = append(out, &systemcheckdata.NodeView{Uuid: view.Uuid, Name: view.Name})
	}
	return out, nil
}

// AgentGet 取节点上的体检结论（路径 /system/check，语义与主节点本机同形）。
func (l checkLister) AgentGet(uuid, path string, out any) error {
	return l.svc.AgentGet(uuid, path, out)
}
