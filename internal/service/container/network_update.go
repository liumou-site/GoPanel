// network_update.go 网络配置更新：子网 / 网关 / 驱动选项 / 内部标记。
//
// network.go 管「建与拆」，本文件补「改」。Docker 对已建网络只接受整体替换，
// 因此按「读现状 → 套用改动 → 全量下发」走通：入参组装与校验落在
// network_spec.go 的纯函数里，由单测覆盖，避免出现第二套字段口径。
package container

import (
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// NetworkUpdateInput 网络更新入参。
//
// 指针字段表示「本次是否要改这一项」：nil = 保持原值。若一律带值下发，前端
// 少传一个字段就等于把它清空 —— 更新接口最容易出的事故就是这个。
type NetworkUpdateInput struct {
	IPv4 *bool `json:"ipv4"` // 是否启用 IPv4
	IPv6 *bool `json:"ipv6"` // 是否启用 IPv6

	IPv4Subnet  *string `json:"ipv4_subnet"`  // IPv4 子网 CIDR（空串=改回自动分配）
	IPv4Gateway *string `json:"ipv4_gateway"` // IPv4 网关
	IPv6Subnet  *string `json:"ipv6_subnet"`  // IPv6 子网 CIDR（空串=改回自动分配）
	IPv6Gateway *string `json:"ipv6_gateway"` // IPv6 网关

	Internal *bool `json:"internal"` // 是否仅允许内部互联

	Options *[]ContainerCreateKV `json:"options"` // 驱动选项（整组替换）
	Labels  *[]ContainerCreateKV `json:"labels"`  // 标签（整组替换）

	Force bool `json:"force"` // 改子网时是否确认会重建网络（须显式勾选）
}

// networkDraft 网络更新的中间状态：从 inspect 读到的「可改字段当前值」。
type networkDraft struct {
	ID       string
	Name     string
	Driver   string
	IPv4     bool
	IPv6     bool
	Internal bool
	Options  map[string]string
	Labels   map[string]string

	IPv4Subnet  string
	IPv4Gateway string
	IPv6Subnet  string
	IPv6Gateway string
}

// UpdateNetwork 更新网络配置。
//
// 与 Docker 的交互只读取 inspect 结果，真正的「怎么改」全在 buildNetworkUpdateOptions
// 里（纯函数），便于单测把子网族、网关归属、开关组合这些容易写错的映射钉住。
//
// 删与建之间有个不可避免的窗口（Docker 没有原子的「改网络」接口）：因此重建参数
// 在**删除之前**就全部组装并校验完毕 —— 窗口里只允许发生引擎调用，不允许再出现
// 「参数不合法」这类本可提前发现的失败。若窗口内重建仍失败，网络已被删除，此时
// 的错误信息要让人知道现状（而不是一句 error），见下方分支。
func (s *Service) UpdateNetwork(ref string, in *NetworkUpdateInput) (*NetworkUpdateResult, error) {
	return s.UpdateNetworkAt(``, ref, in)
}

// UpdateNetworkAt 在指定引擎端点上更新网络；endpoint 为空时使用默认引擎。
func (s *Service) UpdateNetworkAt(endpoint, ref string, in *NetworkUpdateInput) (*NetworkUpdateResult, error) {
	ref = strings.TrimSpace(ref)
	if strings.Compare(ref, ``) == 0 {
		return nil, fmt.Errorf(`网络不能为空`)
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.NetworkInspect(ctx, ref, client.NetworkInspectOptions{})
	if err != nil {
		logger.Error(`读取网络详情失败`, zap.String(`ref`, ref), zap.Error(err))
		// inspect 找不到网络时 Docker 的措辞与「daemon 连不上」不同，
		// 分类器会分别给出「网络不存在」与「引擎不可用」，无需在这里特判。
		return nil, classifyNetworkError(err)
	}
	draft := draftFromNetwork(&res.Network)
	opts, changed, err := buildNetworkUpdateOptions(draft, in)
	if err != nil {
		return nil, err
	}
	if !changed {
		// 入参与现状一致：重建会换取 IP 并断开所有已接入容器，不值得为
		// 「什么都没改」付这个代价。返回原 ID，前端提示「无改动」。
		logger.Info(`网络配置无改动，跳过重建`, zap.String(`name`, draft.Name))
		return &NetworkUpdateResult{ID: draft.ID, Name: draft.Name, IPv4: draft.IPv4, IPv6: draft.IPv6}, nil
	}
	// 重建前确认 daemon 仍支持 IPv6：判据是「改完之后的形态」而非入参 ——
	// 入参没提 IPv6 但网络本是双栈、这次改子网触发重建，同样需要 ipv6 开着。
	// 这一步放在删除之前：现在拦下，网络还在；删完再失败就只剩「重建失败」了。
	if err := s.checkIPv6Available(ipv6UpdateRequested(applyNetworkUpdate(draft, in))); err != nil {
		logger.Warn(`更新网络前置校验未通过`, zap.String(`name`, draft.Name), zap.Error(err))
		return nil, err
	}
	actx, cancelAct := withTimeout(actionTimeout)
	defer cancelAct()
	if _, err := cli.NetworkRemove(actx, draft.Name, client.NetworkRemoveOptions{}); err != nil {
		logger.Error(`更新网络失败（网络被占用）`, zap.String(`name`, draft.Name), zap.Error(err))
		return nil, berrors.Wrap(berrors.CodeDockerNetworkInUse,
			fmt.Sprintf(`网络 %s 正在被容器使用，请先断开网络内所有容器`, draft.Name), err)
	}
	created, err := cli.NetworkCreate(actx, draft.Name, opts)
	if err != nil {
		logger.Error(`更新网络失败（重建出错）`, zap.String(`name`, draft.Name), zap.Error(err))
		// 这一步失败时网络已经被删掉，现状比原因更急：先让用户知道
		// 「东西没了」，再附上引擎原话便于复现。因此不带 cause 之外的猜测。
		return nil, berrors.Wrap(berrors.CodeDockerNetworkRecreateFailed,
			fmt.Sprintf(`网络 %s 已删除但重建失败，请按原配置重新创建`, draft.Name), err)
	}
	enable4, enable6 := opts.EnableIPv4 != nil && *opts.EnableIPv4, opts.EnableIPv6 != nil && *opts.EnableIPv6
	logger.Info(`更新网络成功`, zap.String(`name`, draft.Name),
		zap.String(`id`, created.ID), zap.Bool(`ipv4`, enable4), zap.Bool(`ipv6`, enable6))
	s.InvalidateInfo()
	return &NetworkUpdateResult{
		ID: created.ID, Name: draft.Name, IPv4: enable4, IPv6: enable6,
		Changed: true, Recreated: true, Warning: created.Warning,
	}, nil
}

// draftFromNetwork 把 inspect 结果收敛成可改字段的当前值。
//
// 子网按地址族各取一条 IPAM.Config：Docker 里 v4 / v6 各占一条，取错就会
// 把 IPv6 段填进 IPv4 的位置，随后被族校验拒掉（看起来像「原值不合法」）。
func draftFromNetwork(n *network.Inspect) networkDraft {
	draft := networkDraft{
		ID: n.ID, Name: n.Name, Driver: n.Driver,
		IPv4: n.EnableIPv4, IPv6: n.EnableIPv6,
		Internal: n.Internal,
		Options:  copyStringMap(n.Options),
		Labels:   copyStringMap(n.Labels),
	}
	for _, cfg := range n.IPAM.Config {
		subnet := ``
		if cfg.Subnet.IsValid() {
			subnet = cfg.Subnet.String()
		}
		gateway := ``
		if cfg.Gateway.IsValid() {
			gateway = cfg.Gateway.String()
		}
		switch {
		case cfg.Subnet.IsValid() && cfg.Subnet.Addr().Is6():
			draft.IPv6Subnet, draft.IPv6Gateway = subnet, gateway
		case cfg.Subnet.IsValid():
			draft.IPv4Subnet, draft.IPv4Gateway = subnet, gateway
		}
	}
	return draft
}

// copyStringMap 复制 map（nil 安全；调用方只读，避免把 inspect 结果改坏）。
func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
