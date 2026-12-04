// egress.go 容器主动出站隔离（面板侧开关与规则对账）。
//
// 只拦截“容器主动发起的新连接”（conntrack NEW），不丢弃 ESTABLISHED/RELATED：
// 外部访问容器映射端口的请求及其回包仍正常，容器主动访问外部则被阻断。
// 规则落在 Docker 的 DOCKER-USER 链，按容器 IPv4/IPv6 地址 + 规则备注下发。
package container

import (
	"context"
	"errors"
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"

	"go.uber.org/zap"
)

const (
	egressEngineDocker = `docker`
	egressRulePrefix   = `gopanel-egress:`
)

// ErrEgressUnsupported 表示当前容器网络模式或引擎不支持该隔离方式。
var ErrEgressUnsupported = errors.New(`当前容器网络模式不支持禁止主动出站`)

var egressRepo = containerrepo.NewEgressRepo()

// ContainerEgressStatus 出站隔离开关结果。
type ContainerEgressStatus struct {
	Enabled bool   `json:"enabled"`           // 用户意图是否开启
	Applied bool   `json:"applied"`           // 当前是否已有生效规则（容器运行时）
	Message string `json:"message,omitempty"` // 补充说明（容器停止等）
}

// SetContainerEgress 开启或关闭指定容器的主动出站隔离。
func (s *Service) SetContainerEgress(ref string, blocked bool) (*ContainerEgressStatus, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf(`容器标识不能为空`)
	}
	target, inspect, err := s.inspectDockerForEgress(ref)
	if err != nil {
		return nil, err
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return nil, fmt.Errorf(`%w: 仅支持宿主机本地 Docker 容器`, ErrEgressUnsupported)
	}
	name := egressContainerName(inspect)
	if name == "" {
		return nil, fmt.Errorf(`无法识别容器名称`)
	}

	if !blocked {
		if err := removeEgressRules(egressRuleTag(name)); err != nil {
			return nil, fmt.Errorf(`清理出站隔离规则失败: %w`, err)
		}
		if err := egressRepo.Delete(egressEngineDocker, name); err != nil {
			return nil, fmt.Errorf(`删除出站隔离策略失败: %w`, err)
		}
		return &ContainerEgressStatus{Enabled: false, Applied: false}, nil
	}

	if err := s.ensureEgressSupported(inspect); err != nil {
		return nil, err
	}
	ips := egressContainerIPs(inspect)
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return nil, err
	}
	if err := validateEgressNetworks(context.Background(), cli, inspect); err != nil {
		_ = cli.Close()
		return nil, err
	}
	_ = cli.Close()
	if err := ensureFirewallTools(ips); err != nil {
		return nil, err
	}
	running := inspectRunning(inspect)
	if running && len(ips.all()) == 0 {
		return nil, fmt.Errorf(`%w: 容器没有可用的 IPv4/IPv6 地址`, ErrEgressUnsupported)
	}

	tag := egressRuleTag(name)
	if err := removeEgressRules(tag); err != nil {
		return nil, fmt.Errorf(`清理旧规则失败: %w`, err)
	}
	if running {
		if err := addEgressRules(tag, ips); err != nil {
			_ = removeEgressRules(tag)
			return nil, fmt.Errorf(`下发出站隔离规则失败: %w`, err)
		}
	}

	policy := &containerdata.EgressPolicy{
		Engine:        egressEngineDocker,
		ContainerName: name,
		ContainerID:   strings.TrimSpace(inspect.ID),
		RuleTag:       tag,
		IPv4:          strings.Join(ips.v4, `,`),
		IPv6:          strings.Join(ips.v6, `,`),
	}
	if err := egressRepo.Upsert(policy); err != nil {
		if running {
			_ = removeEgressRules(tag)
		}
		return nil, fmt.Errorf(`保存出站隔离策略失败: %w`, err)
	}
	return &ContainerEgressStatus{
		Enabled: true,
		Applied: running,
		Message: egressMessage(running, ips),
	}, nil
}

// FillContainerEgress 给容器列表合并已开启的出站隔离状态。
func (s *Service) FillContainerEgress(items []ContainerItem) {
	policies, err := egressRepo.List()
	if err != nil {
		logger.Warn(`读取容器出站隔离策略失败`, zap.Error(err))
		return
	}
	blocked := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		if p.Engine == egressEngineDocker && p.ContainerName != "" {
			blocked[p.ContainerName] = struct{}{}
		}
	}
	for i := range items {
		engine := strings.ToLower(strings.TrimSpace(items[i].Engine))
		if engine == "" {
			engine = egressEngineDocker
		}
		if engine != egressEngineDocker {
			continue
		}
		if _, ok := blocked[items[i].Name]; ok {
			items[i].EgressBlocked = true
		}
	}
}

// ReconcileContainerEgress 按数据库中的策略重放/清理 DOCKER-USER 规则。
//
// 面板启动、Docker daemon 重启后调用；容器已停止时只清规则，待启动后再下发。
func (s *Service) ReconcileContainerEgress() {
	policies, err := egressRepo.List()
	if err != nil {
		logger.Warn(`对账容器出站隔离策略失败`, zap.Error(err))
		return
	}
	active := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		if p.RuleTag != "" {
			active[p.RuleTag] = struct{}{}
		}
	}
	if err := cleanupOrphanEgressRules(active); err != nil {
		logger.Warn(`清理孤儿出站隔离规则失败`, zap.Error(err))
	}
	for _, p := range policies {
		s.reconcileOneEgress(p)
	}
}

func (s *Service) reconcileOneEgress(policy containerdata.EgressPolicy) {
	if policy.Engine != egressEngineDocker || policy.ContainerName == "" {
		return
	}
	target, inspect, err := s.inspectDockerForEgress(egressPolicyRef(policy))
	if err != nil {
		logger.Warn(`对账出站隔离时读取容器失败`, zap.String(`name`, policy.ContainerName), zap.Error(err))
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	if err := s.applyExistingEgress(policy, target, inspect); err != nil {
		logger.Warn(`对账出站隔离失败`, zap.String(`name`, policy.ContainerName), zap.Error(err))
	}
}
