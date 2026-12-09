// egress.go 容器主动出站隔离（面板侧开关与规则对账）。
//
// 只拦截“容器主动发起的新连接”（conntrack NEW），不丢弃 ESTABLISHED/RELATED：
// 外部访问容器映射端口的请求及其回包仍正常，容器主动访问外部则被阻断。
//
// Docker 规则落在宿主机 DOCKER-USER 链；Kiri / Podman / nerdctl / LXC 在容器
// 自己的网络命名空间 OUTPUT 链下发规则。两条路径都按容器 IP + 规则备注定位。
package container

import (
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
	if strings.Compare(ref, "") == 0 {
		return nil, fmt.Errorf(`容器标识不能为空`)
	}
	target, inspect, err := s.inspectEgressContainer(ref)
	if err != nil {
		return nil, err
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return nil, fmt.Errorf(`%w: 仅支持宿主机本地容器引擎`, ErrEgressUnsupported)
	}
	engine := defaultEgressEngine(target.Kind)
	name := egressContainerName(inspect)
	if strings.Compare(name, "") == 0 {
		return nil, fmt.Errorf(`无法识别容器名称`)
	}
	pid := inspectPID(inspect)
	oldPolicy, _ := egressRepo.Find(engine, name)
	oldTags := egressPolicyTags(oldPolicy, engine, name)

	if !blocked {
		if err := removeEgressRules(engine, pid, oldTags...); err != nil {
			return nil, fmt.Errorf(`清理出站隔离规则失败: %w`, err)
		}
		if err := egressRepo.Delete(engine, name); err != nil {
			return nil, fmt.Errorf(`删除出站隔离策略失败: %w`, err)
		}
		return &ContainerEgressStatus{Enabled: false, Applied: false}, nil
	}

	if err := s.validateEgressTarget(target, inspect); err != nil {
		return nil, err
	}
	ips := egressContainerIPs(inspect)
	if pid > 0 && len(ips.all()) == 0 {
		return nil, fmt.Errorf(`%w: 容器没有可用的 IPv4/IPv6 地址`, ErrEgressUnsupported)
	}
	if err := ensureEgressPrerequisites(engine, pid, ips); err != nil {
		return nil, err
	}
	if err := removeEgressRules(engine, pid, oldTags...); err != nil {
		return nil, fmt.Errorf(`清理旧规则失败: %w`, err)
	}

	tag := egressRuleTag(engine, name)
	if pid > 0 {
		if err := addEgressRules(engine, pid, tag, ips); err != nil {
			_ = removeEgressRules(engine, pid, tag)
			return nil, fmt.Errorf(`下发出站隔离规则失败: %w`, err)
		}
	}
	policy := &containerdata.EgressPolicy{
		Engine:        engine,
		ContainerName: name,
		ContainerID:   strings.TrimSpace(inspect.ID),
		RuleTag:       tag,
		IPv4:          strings.Join(ips.v4, `,`),
		IPv6:          strings.Join(ips.v6, `,`),
	}
	if err := egressRepo.Upsert(policy); err != nil {
		if pid > 0 {
			_ = removeEgressRules(engine, pid, tag)
		}
		return nil, fmt.Errorf(`保存出站隔离策略失败: %w`, err)
	}
	return &ContainerEgressStatus{
		Enabled: true,
		Applied: pid > 0,
		Message: egressMessage(pid > 0, ips),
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
		if strings.Compare(p.ContainerName, "") == 0 {
			continue
		}
		blocked[egressPolicyKey(p.Engine, p.ContainerName)] = struct{}{}
	}
	for i := range items {
		engine := defaultEgressEngine(items[i].Engine)
		if _, ok := blocked[egressPolicyKey(engine, items[i].Name)]; ok {
			items[i].EgressBlocked = true
		}
	}
}

func egressPolicyKey(engine, name string) string {
	return defaultEgressEngine(engine) + "\x00" + name
}

// ReconcileContainerEgress 按数据库中的策略重放/清理宿主机规则。
//
// 面板启动、Docker daemon 重启后调用；容器已停止时只清规则，待启动后再下发。
// 旧版 DOCKER-USER 中不属于当前策略的规则会被清理，避免升级后残留。
func (s *Service) ReconcileContainerEgress() {
	policies, err := egressRepo.List()
	if err != nil {
		logger.Warn(`对账容器出站隔离策略失败`, zap.Error(err))
		return
	}
	active := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		if strings.Compare(p.RuleTag, "") != 0 {
			active[p.RuleTag] = struct{}{}
		}
	}
	if err := cleanupOrphanHostEgressRules(active); err != nil {
		logger.Warn(`清理孤儿出站隔离规则失败`, zap.Error(err))
	}
	for _, p := range policies {
		s.reconcileOneEgress(p)
	}
}

func (s *Service) reconcileOneEgress(policy containerdata.EgressPolicy) {
	if strings.Compare(policy.ContainerName, "") == 0 {
		return
	}
	target, inspect, err := s.inspectEgressContainerInEngine(policy.Engine, egressPolicyRef(policy))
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
