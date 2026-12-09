// egress_inspect.go 出站隔离的容器定位、网络能力校验与规则备注生成。
//
// 容器列表会聚合本机全部引擎，因此这里不能只认 Docker：按容器 ID/名称
// 逐个端点 inspect，命中唯一容器后由调用方按 target.Kind 选择规则下发方式。
// Docker 使用宿主机 DOCKER-USER 链；其余引擎在容器自己的网络命名空间 OUTPUT
// 链下发规则，避免依赖各引擎私有防火墙链或 bridge-netfilter 开关。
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

// inspectEgressContainer 在所有本地引擎中定位唯一容器。
func (s *Service) inspectEgressContainer(ref string) (RuntimeTarget, *container.InspectResponse, error) {
	return s.inspectEgressContainerInEngine(``, ref)
}

// inspectEgressContainerInEngine 在指定引擎类型内定位容器；engine 为空表示全部。
func (s *Service) inspectEgressContainerInEngine(engine, ref string) (RuntimeTarget, *container.InspectResponse, error) {
	ref = strings.TrimSpace(ref)
	if strings.Compare(ref, ``) == 0 {
		return RuntimeTarget{}, nil, fmt.Errorf(`容器标识不能为空`)
	}
	engine = normalizeEgressEngine(engine)
	targets, err := s.containerTargets()
	if err != nil {
		return RuntimeTarget{}, nil, err
	}
	var lastErr error
	var foundTarget RuntimeTarget
	var foundInspect *container.InspectResponse
	for _, target := range targets {
		if !isLocalEgressEndpoint(target.Endpoint) {
			continue
		}
		if strings.Compare(engine, ``) != 0 && !strings.EqualFold(normalizeEgressEngine(target.Kind), engine) {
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
		if foundInspect != nil && strings.Compare(foundTarget.Endpoint, target.Endpoint) != 0 {
			return RuntimeTarget{}, nil, errAmbiguousContainerRef
		}
		foundTarget, foundInspect = target, &res.Container
		rememberContainerEndpoint(target.Endpoint, strings.TrimSpace(res.Container.ID))
	}
	if foundInspect != nil {
		return foundTarget, foundInspect, nil
	}
	if lastErr != nil {
		return RuntimeTarget{}, nil, fmt.Errorf(`读取容器详情失败: %w`, lastErr)
	}
	if strings.Compare(engine, ``) != 0 {
		return RuntimeTarget{}, nil, fmt.Errorf(`未找到可用的本地 %s 引擎`, egressEngineLabel(engine))
	}
	return RuntimeTarget{}, nil, fmt.Errorf(`未找到可用的本地容器引擎`)
}

// egressPolicyRef 优先使用当前容器 ID，避免容器改名后按旧名称找不到。
func egressPolicyRef(policy containerdata.EgressPolicy) string {
	if ref := strings.TrimSpace(policy.ContainerID); strings.Compare(ref, ``) != 0 {
		return ref
	}
	return strings.TrimSpace(policy.ContainerName)
}

// ensureEgressSupported 校验容器具备独立网络命名空间。
//
// Docker 仍限定 bridge/nat 网络并由宿主机 DOCKER-USER 链执行；其他引擎不再
// 依赖各自的网络驱动名称（Kiri/nerdctl/LXC 的 inspect 字段并不统一），统一
// 进入容器网络命名空间操作 OUTPUT 链。
func (s *Service) ensureEgressSupported(target RuntimeTarget, cli *client.Client, inspect *container.InspectResponse) error {
	if inspect.HostConfig == nil {
		return fmt.Errorf(`%w: 缺少容器网络配置`, ErrEgressUnsupported)
	}
	mode := strings.ToLower(strings.TrimSpace(string(inspect.HostConfig.NetworkMode)))
	switch {
	case strings.EqualFold(mode, `host`):
		return fmt.Errorf(`%w: host 网络容器没有独立网络命名空间`, ErrEgressUnsupported)
	case strings.EqualFold(mode, `none`):
		return fmt.Errorf(`%w: none 网络容器本身无法访问外部`, ErrEgressUnsupported)
	case strings.HasPrefix(mode, `container:`):
		return fmt.Errorf(`%w: 共享其他容器网络命名空间`, ErrEgressUnsupported)
	}
	if inspect.NetworkSettings == nil || len(inspect.NetworkSettings.Networks) == 0 {
		return fmt.Errorf(`%w: 容器未加入可识别的网络`, ErrEgressUnsupported)
	}
	if inspectRunning(inspect) && (inspect.State == nil || inspect.State.Pid <= 0) {
		return fmt.Errorf(`%w: 无法获取容器网络命名空间进程`, ErrEgressUnsupported)
	}
	if strings.EqualFold(defaultEgressEngine(target.Kind), egressEngineDocker) && cli != nil {
		if err := validateEgressNetworks(context.Background(), cli, inspect); err != nil {
			return err
		}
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
				if _, ok := seen4[s]; !ok && strings.Compare(s, ``) != 0 {
					seen4[s] = struct{}{}
					out.v4 = append(out.v4, s)
				}
			}
		}
		if ep.GlobalIPv6Address.IsValid() {
			addr := ep.GlobalIPv6Address.Unmap()
			if addr.Is6() {
				s := addr.String()
				if _, ok := seen6[s]; !ok && strings.Compare(s, ``) != 0 {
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
		if ep == nil || strings.Compare(strings.TrimSpace(ep.NetworkID), ``) == 0 {
			return fmt.Errorf(`%w: 网络 %s 缺少 ID`, ErrEgressUnsupported, name)
		}
		res, err := cli.NetworkInspect(ctx, ep.NetworkID, client.NetworkInspectOptions{})
		if err != nil {
			return fmt.Errorf(`读取网络 %s 失败: %w`, name, err)
		}
		driver := strings.ToLower(strings.TrimSpace(res.Network.Driver))
		if strings.Compare(driver, `bridge`) != 0 && strings.Compare(driver, `nat`) != 0 {
			return fmt.Errorf(`%w: 网络 %s 的驱动为 %s，仅支持 bridge`, ErrEgressUnsupported, name, driver)
		}
	}
	return nil
}

func inspectRunning(inspect *container.InspectResponse) bool {
	return inspect.State != nil && inspect.State.Running
}

func inspectPID(inspect *container.InspectResponse) int {
	if inspect.State == nil || !inspect.State.Running {
		return 0
	}
	return inspect.State.Pid
}

func egressContainerName(inspect *container.InspectResponse) string {
	return strings.TrimPrefix(strings.TrimSpace(inspect.Name), `/`)
}

func isLocalEgressEndpoint(endpoint string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(endpoint)), `unix://`)
}

// validateEgressTarget 按引擎创建临时客户端并校验网络能力；Docker 专属校验
// 只在 Docker 分支执行，其他引擎使用 netns 规则。
func (s *Service) validateEgressTarget(target RuntimeTarget, inspect *container.InspectResponse) error {
	var cli *client.Client
	if strings.EqualFold(defaultEgressEngine(target.Kind), egressEngineDocker) {
		var err error
		cli, err = newClientAt(target.Endpoint)
		if err != nil {
			return fmt.Errorf(`连接 Docker 引擎失败: %w`, err)
		}
		defer func() { _ = cli.Close() }()
	}
	return s.ensureEgressSupported(target, cli, inspect)
}

// egressPolicyTags 返回当前策略及相关旧备注：用于升级后同时清理旧规则。
func egressPolicyTags(policy *containerdata.EgressPolicy, engine, name string) []string {
	seen := make(map[string]struct{}, 4)
	out := make([]string, 0, 4)
	appendTag := func(tag string) {
		tag = strings.TrimSpace(tag)
		if strings.Compare(tag, ``) == 0 {
			return
		}
		if _, ok := seen[tag]; ok {
			return
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	if policy != nil {
		appendTag(policy.RuleTag)
	}
	appendTag(egressRuleTag(engine, name))
	if strings.EqualFold(defaultEgressEngine(engine), egressEngineDocker) {
		appendTag(legacyEgressRuleTag(name))
	}
	return out
}

func normalizeEgressEngine(engine string) string {
	return strings.ToLower(strings.TrimSpace(engine))
}

// defaultEgressEngine 把历史空值视为 Docker；用于落库与前端默认展示。
func defaultEgressEngine(engine string) string {
	if normalized := normalizeEgressEngine(engine); strings.Compare(normalized, ``) != 0 {
		return normalized
	}
	return egressEngineDocker
}

func egressEngineLabel(engine string) string {
	switch defaultEgressEngine(engine) {
	case egressEngineDocker:
		return `Docker`
	case `kiri`:
		return `Kiri`
	case `podman`:
		return `Podman`
	case `nerdctl`:
		return `nerdctl`
	case `lxc`:
		return `LXC`
	default:
		return engine
	}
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

// egressRuleTag 由引擎与容器名生成稳定规则备注，避免同名容器跨引擎互相误删。
func egressRuleTag(engine, name string) string {
	sum := sha256.Sum256([]byte(defaultEgressEngine(engine) + "\x00" + name))
	return egressRulePrefix + hex.EncodeToString(sum[:8])
}

// legacyEgressRuleTag 旧版只对 Docker 容器名取哈希；升级后用于清理残留规则。
func legacyEgressRuleTag(name string) string {
	sum := sha256.Sum256([]byte(egressEngineDocker + "\x00" + name))
	return egressRulePrefix + hex.EncodeToString(sum[:8])
}
