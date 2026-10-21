// join_guard.go 「最多两级节点」约束。
//
// 拓扑只允许「主节点 → 子节点」一层：本机一旦作为子节点接入上级面板，
// 就不再受理其他节点发来的加入申请，也不能再审批通过任何申请——
// 否则会形成 主 → 子 → 孙 的三级链，主节点的资源反代与令牌管理都将失序。
//
// 判定来源是子节点侧的接入状态：已被上级纳管（已领到专属 API Key）。
// 仅填了主节点地址、还在等审批的面板不算子节点——它尚未被任何人纳管。
// hostnode（主节点侧）不直接引用 nodeagent（子节点侧）服务：两者是相反方向
// 的职责，直接互引会把边界揉在一起，这里由装配层注入判定函数（与证书重载、
// DNS 校验的桥接同一模式）。
package hostnode

import "errors"

// ErrChildNode 本机已作为子节点接入上级面板，不再接收其他节点加入（最多两级）。
var ErrChildNode = errors.New(`本机已作为子节点接入上级面板，最多支持两级节点`)

// childNodeChecker 本机接入状态判定（由 server 装配层注入；nil 表示未接入）。
var childNodeChecker func() bool

// SetChildNodeChecker 注入「本机是否已作为子节点接入上级面板」判定。
// 启动装配时调用一次；传 nil 表示恢复未接入状态（主要供测试清理）。
func SetChildNodeChecker(fn func() bool) { childNodeChecker = fn }

// checkChildNode 本机是子节点时返回 ErrChildNode。
func checkChildNode() error {
	if childNodeChecker != nil && childNodeChecker() {
		return ErrChildNode
	}
	return nil
}
