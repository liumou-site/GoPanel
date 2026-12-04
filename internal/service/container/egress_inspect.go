// egress_inspect.go 容器网络能力校验与规则备注生成。
package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func (s *Service) inspectDockerForEgress(ref string) (RuntimeTarget, *container.InspectResponse, error) {
	ref = strings.TrimSpace(ref)
	if ref == `` {
		return RuntimeTarget{}, nil, fmt.Errorf(`容器标识不能为空`)
	}
	targets, err := s.containerTargets()
	if err != nil {
		return RuntimeTarget{}, nil, err
	}
	var lastErr error
	for _, target := range targets {
		if target.Kind != egressEngineDocker || !isLocalEgressEndpoint(target.Endpoint) {
			continue
		}
		cli, cerr := newClientAt(target.Endpoint)
		if cerr != nil {
			lastErr = cerr
			continue
		}
		res, ierr := cli.ContainerInspect(context.Background(), ref, client.ContainerInspectOptions{})
		_ = cli.Close()
		if ierr != nil {
			lastErr = ierr
			continue
		}
		rememberContainerEndpoint(target.Endpoint, strings.TrimSpace(res.Container.ID))
		return target, &res.Container, nil
	}
	if lastErr != nil {
		return RuntimeTarget{}, nil, fmt.Errorf(`读取容器详情失败: %w`, lastErr)
	}
	return RuntimeTarget{}, nil, fmt.Errorf(`未找到可用的宿主机 Docker 引擎`)
}

func egressPolicyRef(policy containerdata.EgressPolicy) string {
	if ref := strings.TrimSpace(policy.ContainerID); ref != `` {
		return ref
	}
	return strings.TrimSpace(policy.ContainerName)
}

func (s *Service) ensureEgressSupported(inspect *container.InspectResponse) error {
	if inspect.HostConfig == nil {
		return fmt.Errorf(`%w: 缺少容器网络配置`, ErrEgressUnsupported)
	}
	mode := strings.ToLower(strings.TrimSpace(string(inspect.HostConfig.NetworkMode)))
	switch {
	case mode == `host`:
		return fmt.Errorf(`%w: host 网络容器没有独立网络命名空间`, ErrEgressUnsupported)
	case mode == `none`:
		return fmt.Errorf(`%w: none 网络容器本身无法访问外部`, ErrEgressUnsupported)
	case strings.HasPrefix(mode, `container:`):
		return fmt.Errorf(`%w: 共享其他容器网络命名空间`, ErrEgressUnsupported)
	}
	if inspect.NetworkSettings == nil || len(inspect.NetworkSettings.Networks) == 0 {
		return fmt.Errorf(`%w: 容器未加入可识别的网络`, ErrEgressUnsupported)
	}
	return nil
}

type egressIPs struct {
	v4 []string
	v6 []string
}

func (e egressIPs) all() []string {
	out := make([]string, 0, len(e.v4)+len(e.v6))
	out = append(out, e.v4...)
	out = append(out, e.v6...)
	return out
}

func egressContainerIPs(inspect *container.InspectResponse) egressIPs {
	var out egressIPs
	if inspect.NetworkSettings == nil {
		return out
	}
	seen4 := make(map[string]struct{})
	seen6 := make(map[string]struct{})
	for _, ep := range inspect.NetworkSettings.Networks {
		if ep == nil {
			continue
		}
		if ep.IPAddress.IsValid() {
			addr := ep.IPAddress.Unmap()
			if addr.Is4() {
				s := addr.String()
				if _, ok := seen4[s]; !ok && s != `` {
					seen4[s] = struct{}{}
					out.v4 = append(out.v4, s)
				}
			}
		}
		if ep.GlobalIPv6Address.IsValid() {
			addr := ep.GlobalIPv6Address.Unmap()
			if addr.Is6() {
				s := addr.String()
				if _, ok := seen6[s]; !ok && s != `` {
					seen6[s] = struct{}{}
					out.v6 = append(out.v6, s)
				}
			}
		}
	}
	return out
}

func validateEgressNetworks(ctx context.Context, cli *client.Client, inspect *container.InspectResponse) error {
	if inspect.NetworkSettings == nil {
		return fmt.Errorf(`%w: 缺少网络配置`, ErrEgressUnsupported)
	}
	for name, ep := range inspect.NetworkSettings.Networks {
		if ep == nil || strings.TrimSpace(ep.NetworkID) == `` {
			return fmt.Errorf(`%w: 网络 %s 缺少 ID`, ErrEgressUnsupported, name)
		}
		res, err := cli.NetworkInspect(ctx, ep.NetworkID, client.NetworkInspectOptions{})
		if err != nil {
			return fmt.Errorf(`读取网络 %s 失败: %w`, name, err)
		}
		driver := strings.ToLower(strings.TrimSpace(res.Network.Driver))
		if driver != `bridge` && driver != `nat` {
			return fmt.Errorf(`%w: 网络 %s 的驱动为 %s，仅支持 bridge`, ErrEgressUnsupported, name, driver)
		}
	}
	return nil
}

func inspectRunning(inspect *container.InspectResponse) bool {
	return inspect.State != nil && inspect.State.Running
}

func egressContainerName(inspect *container.InspectResponse) string {
	return strings.TrimPrefix(strings.TrimSpace(inspect.Name), `/`)
}

func isLocalEgressEndpoint(endpoint string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(endpoint)), `unix://`)
}

func ensureFirewallTools(ips egressIPs) error {
	if len(ips.v4) > 0 && !commandExists(`iptables`) {
		return fmt.Errorf(`宿主机缺少 iptables，无法下发 IPv4 出站隔离规则`)
	}
	if len(ips.v6) > 0 && !commandExists(`ip6tables`) {
		return fmt.Errorf(`宿主机缺少 ip6tables，无法下发 IPv6 出站隔离规则`)
	}
	return nil
}

func egressMessage(running bool, ips egressIPs) string {
	if !running {
		return `策略已保存，容器启动后自动生效`
	}
	if len(ips.v6) == 0 {
		return `仅按 IPv4 地址下发规则；外部访问容器映射端口不受影响`
	}
	return `已按 IPv4/IPv6 地址下发规则；外部访问容器映射端口不受影响`
}

// egressRuleTag 由容器名生成稳定规则备注，避免容器重建/IP 变化后无法定位旧规则。
func egressRuleTag(name string) string {
	sum := sha256.Sum256([]byte(egressEngineDocker + "\x00" + name))
	return egressRulePrefix + hex.EncodeToString(sum[:8])
}
