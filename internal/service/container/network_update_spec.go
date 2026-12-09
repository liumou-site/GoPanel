// network_update_spec.go 网络更新的入参校验与创建参数组装（纯函数不触 Docker）。
//
// 与 network_spec.go 同源：子网 / 网关的解析复用那里的 parseSubnet，
// 本文件只管「在现状之上叠加改动」这件事 —— 哪些字段算改过、改子网要不要
// 确认、关掉协议后残留的子网怎么处置。由单测覆盖。
package container

import (
	"fmt"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// NetworkUpdateResult 网络更新结果。
//
// 更新走的是「删除 + 重建」（Docker 对已建网络只接受整体替换），故
// Recreated 恒为 true；ID 会变，调用方需按新 ID 刷新。
type NetworkUpdateResult struct {
	ID        string   `json:"id"`        // 更新后的网络 ID（重建后与原先不同）
	Name      string   `json:"name"`      // 网络名（不变）
	IPv4      bool     `json:"ipv4"`      // 更新后是否启用 IPv4
	IPv6      bool     `json:"ipv6"`      // 更新后是否启用 IPv6
	Changed   bool     `json:"changed"`   // 是否有实际改动（无改动则不发重建请求）
	Recreated bool     `json:"recreated"` // 是否已重建（Docker 语义下等价于「已更新」）
	Warning   []string `json:"warning"`   // Docker 返回的告警
}

// applyNetworkUpdate 在现状之上叠加本次改动，返回「改完之后应该长什么样」。
//
// 单独成函数是因为有两个调用方：组装重建参数（buildNetworkUpdateOptions），
// 以及重建前的能力预检（判断改完是否仍是 IPv6 网络，见 network_ipv6.go）。
// 两处若各拼一遍字段，迟早会出现「预检按入参判、组装按结果判」的口径分裂。
func applyNetworkUpdate(draft networkDraft, in *NetworkUpdateInput) networkDraft {
	next := draft
	if in.IPv4 != nil {
		next.IPv4 = *in.IPv4
	}
	if in.IPv6 != nil {
		next.IPv6 = *in.IPv6
	}
	if in.Internal != nil {
		next.Internal = *in.Internal
	}
	if in.Options != nil {
		next.Options = kvListMap(*in.Options)
	}
	if in.Labels != nil {
		next.Labels = kvListMap(*in.Labels)
	}
	if in.IPv4Subnet != nil {
		next.IPv4Subnet = strings.TrimSpace(*in.IPv4Subnet)
	}
	if in.IPv4Gateway != nil {
		next.IPv4Gateway = strings.TrimSpace(*in.IPv4Gateway)
	}
	if in.IPv6Subnet != nil {
		next.IPv6Subnet = strings.TrimSpace(*in.IPv6Subnet)
	}
	if in.IPv6Gateway != nil {
		next.IPv6Gateway = strings.TrimSpace(*in.IPv6Gateway)
	}
	return next
}

// buildNetworkUpdateOptions 在现状（draft）上套用改动，组装重建用的创建参数。
//
// 返回 changed=false 表示入参与现状一致：此时**不发任何请求** —— 重建会换掉
// 网络 ID 并断开所有已接入容器，为了「没改」的提交付这个代价不值。
//
// 改子网必须显式带 force：那会连带重建网络，把已接入的容器全部断开，
// 属于「用户以为只是改个网关」的高危动作，必须由前端二次确认后显式授权。
func buildNetworkUpdateOptions(draft networkDraft, in *NetworkUpdateInput) (client.NetworkCreateOptions, bool, error) {
	if in == nil {
		return client.NetworkCreateOptions{}, false, fmt.Errorf(`参数不能为空`)
	}
	next := applyNetworkUpdate(draft, in)
	if err := validateNetworkUpdate(draft, next, in); err != nil {
		return client.NetworkCreateOptions{}, false, err
	}
	if !networkUpdateChanged(draft, next) {
		// 归一化后等价（如把 172.30.0.0 写成省略位宽的形态）：不重建，
		// 但也不必因为「写过子网字段」就要求确认 —— 什么都没变。
		return client.NetworkCreateOptions{}, false, nil
	}
	// 既没勾 IPv4 也没勾 IPv6：Docker 会建出一个谁也接不进去的网络，
	// 在此拦下（创建时两个开关都能不开，更新时则是明确的误操作）
	if !next.IPv4 && !next.IPv6 {
		return client.NetworkCreateOptions{}, false, fmt.Errorf(`IPv4 与 IPv6 至少启用一项`)
	}
	enable4, enable6 := next.IPv4, next.IPv6
	return client.NetworkCreateOptions{
		Driver:     draft.Driver,
		EnableIPv4: &enable4,
		EnableIPv6: &enable6,
		IPAM:       buildNetworkUpdateIPAM(next),
		Internal:   next.Internal,
		Options:    next.Options,
		Labels:     next.Labels,
	}, true, nil
}

// buildNetworkUpdateIPAM 组装重建用的 IPAM（与创建同口径：各协议一条 Config）。
func buildNetworkUpdateIPAM(next networkDraft) *network.IPAM {
	cfg := []network.IPAMConfig{}
	if next.IPv4 && strings.Compare(next.IPv4Subnet, ``) != 0 {
		if sub, gw, err := parseSubnet(`IPv4`, next.IPv4Subnet, next.IPv4Gateway, false); err == nil {
			cfg = append(cfg, network.IPAMConfig{Subnet: sub, Gateway: gw})
		}
	}
	if next.IPv6 && strings.Compare(next.IPv6Subnet, ``) != 0 {
		if sub, gw, err := parseSubnet(`IPv6`, next.IPv6Subnet, next.IPv6Gateway, true); err == nil {
			cfg = append(cfg, network.IPAMConfig{Subnet: sub, Gateway: gw})
		}
	}
	if len(cfg) == 0 {
		return nil
	}
	return &network.IPAM{Config: cfg}
}

// networkUpdateChanged 判断改动是否触及需要重建网络的字段。
//
// 驱动无法在更新中修改（Docker 也不允许），故不参与比较；子网拿归一化后的
// 值比 —— 否则用户把 `172.30.0.0` 改成 `172.30.0.0/24` 会被当成有改动，
// 白白重建一次网络。
func networkUpdateChanged(draft, next networkDraft) bool {
	if draft.IPv4 != next.IPv4 || draft.IPv6 != next.IPv6 || draft.Internal != next.Internal {
		return true
	}
	if !sameStringMap(draft.Options, next.Options) || !sameStringMap(draft.Labels, next.Labels) {
		return true
	}
	return !sameSubnetText(draft.IPv4Subnet, next.IPv4Subnet, `IPv4`) ||
		!sameSubnetText(draft.IPv6Subnet, next.IPv6Subnet, `IPv6`) ||
		strings.Compare(normalizeSubnetText(draft.IPv4Gateway, `IPv4`), normalizeSubnetText(next.IPv4Gateway, `IPv4`)) != 0 ||
		strings.Compare(normalizeSubnetText(draft.IPv6Gateway, `IPv6`), normalizeSubnetText(next.IPv6Gateway, `IPv6`)) != 0
}

// validateNetworkUpdate 校验改动后的组合是否可下发（错误信息指名具体字段）。
func validateNetworkUpdate(draft, next networkDraft, in *NetworkUpdateInput) error {
	if !next.IPv4 && !next.IPv6 && (in.IPv4 != nil || in.IPv6 != nil) {
		return fmt.Errorf(`IPv4 与 IPv6 至少启用一项`)
	}
	if !next.IPv4 {
		// 关掉某协议时其子网一并作废：留着会让用户以为还在用
		next.IPv4Subnet, next.IPv4Gateway = ``, ``
	}
	if !next.IPv6 {
		next.IPv6Subnet, next.IPv6Gateway = ``, ``
	}
	if strings.Compare(next.IPv4Subnet, ``) != 0 {
		if _, _, err := parseSubnet(`IPv4`, next.IPv4Subnet, next.IPv4Gateway, false); err != nil {
			return err
		}
	} else if strings.Compare(next.IPv4Gateway, ``) != 0 && subnetEdited(in) {
		return fmt.Errorf(`IPv4 网关需在填写子网后设置`)
	}
	if strings.Compare(next.IPv6Subnet, ``) != 0 {
		if _, _, err := parseSubnet(`IPv6`, next.IPv6Subnet, next.IPv6Gateway, true); err != nil {
			return err
		}
	} else if strings.Compare(next.IPv6Gateway, ``) != 0 && subnetEdited(in) {
		return fmt.Errorf(`IPv6 网关需在填写子网后设置`)
	}
	// 子网确实变了才要确认：只把 172.30.0.0/24 写成 172.30.0.0 不算改动，
	// 不拿二次确认去打扰这种提交。确认门禁落在真正会重建的那条路径上。
	if subnetEdited(in) && networkUpdateChanged(draft, next) && !in.Force {
		return fmt.Errorf(`修改子网会重建网络并断开已接入的容器，需显式确认`)
	}
	return nil
}

// subnetEdited 本次提交是否动过子网 / 网关字段。
func subnetEdited(in *NetworkUpdateInput) bool {
	return in.IPv4Subnet != nil || in.IPv4Gateway != nil ||
		in.IPv6Subnet != nil || in.IPv6Gateway != nil
}

// sameSubnetText 比较子网：先归一化（补默认位宽、掩成网络地址）再按文本比。
func sameSubnetText(draft, next, label string) bool {
	return strings.Compare(normalizeSubnetText(draft, label), normalizeSubnetText(next, label)) == 0
}

// normalizeSubnetText 子网归一化文本；空值或非法值原样返回（非法值由校验层报错）。
func normalizeSubnetText(value, label string) string {
	text := strings.TrimSpace(value)
	if strings.Compare(text, ``) == 0 {
		return ``
	}
	prefix, err := parseSubnetPrefix(text, strings.Compare(label, `IPv6`) == 0)
	if err != nil {
		return text
	}
	return prefix.Masked().String()
}

// kvListMap 把键值对列表转成 map（丢弃空 Key）。
func kvListMap(list []ContainerCreateKV) map[string]string {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]string, len(list))
	for _, kv := range list {
		key := strings.TrimSpace(kv.Key)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		out[key] = strings.TrimSpace(kv.Value)
	}
	return out
}

// sameStringMap 比较两个选项 / 标签集合是否等价（键序无关）。
func sameStringMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || strings.Compare(bv, v) != 0 {
			return false
		}
	}
	return true
}
