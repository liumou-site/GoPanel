// egress_lifecycle.go 容器生命周期与规则对账（启停 / 删除 / 改名后的策略同步）。
package container

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"

	"github.com/moby/moby/api/types/container"
	"go.uber.org/zap"
)

// SyncContainerEgress 容器启动/重启成功后重放策略（容器停止时清理旧规则）。
func (s *Service) SyncContainerEgress(ref string) {
	target, inspect, err := s.inspectEgressContainer(ref)
	if err != nil {
		logger.Warn(`同步出站隔离时读取容器失败`, zap.String(`id`, ref), zap.Error(err))
		return
	}
	engine := defaultEgressEngine(target.Kind)
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	policy, err := egressRepo.Find(engine, egressContainerName(inspect))
	if err != nil || policy == nil {
		return
	}
	if err := s.applyExistingEgress(*policy, target, inspect); err != nil {
		logger.Warn(`同步出站隔离失败`, zap.String(`name`, policy.ContainerName), zap.Error(err))
	}
}

// DropContainerEgressByID 仅按当前容器 ID 清理策略与规则，不做额外 inspect。
func (s *Service) DropContainerEgressByID(ref string) {
	policy, err := egressRepo.FindByContainerID(ref)
	if err != nil || policy == nil {
		return
	}
	_ = removeEgressRules(defaultEgressEngine(policy.Engine), 0, policy.RuleTag)
	_ = egressRepo.DeleteByID(policy.ID)
}

// DropContainerEgress 容器删除后清理策略与规则（按 ID 或名称兜底）。
func (s *Service) DropContainerEgress(ref string) {
	policy, err := egressRepo.FindByContainerID(ref)
	if err == nil && policy != nil {
		_ = removeEgressRules(defaultEgressEngine(policy.Engine), 0, policy.RuleTag)
		_ = egressRepo.DeleteByID(policy.ID)
		return
	}
	target, inspect, err := s.inspectEgressContainer(ref)
	if err != nil {
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	engine := defaultEgressEngine(target.Kind)
	name := egressContainerName(inspect)
	policy, err = egressRepo.Find(engine, name)
	if err == nil && policy != nil {
		_ = removeEgressRules(engine, 0, policy.RuleTag)
		_ = egressRepo.Delete(engine, name)
	}
}

// RenameContainerEgress 容器改名后迁移策略，避免规则备注与策略名失配。
func (s *Service) RenameContainerEgress(ref, newName string) {
	policy, err := egressRepo.FindByContainerID(ref)
	if err != nil || policy == nil {
		return
	}
	newName = strings.TrimSpace(newName)
	if strings.Compare(policy.ContainerName, newName) == 0 {
		return
	}
	engine := defaultEgressEngine(policy.Engine)
	target, inspect, err := s.inspectEgressContainerInEngine(engine, newName)
	if err != nil {
		_ = removeEgressRules(engine, 0, policy.RuleTag)
		logger.Warn(`迁移出站隔离策略失败`, zap.String(`name`, newName), zap.Error(err))
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	pid := inspectPID(inspect)
	newTag := egressRuleTag(engine, newName)
	ips := egressContainerIPs(inspect)
	if pid > 0 {
		if err := ensureEgressPrerequisites(engine, pid, ips); err != nil {
			logger.Warn(`迁移出站隔离规则失败`, zap.String(`name`, newName), zap.Error(err))
			return
		}
		if err := addEgressRules(engine, pid, newTag, ips); err != nil {
			logger.Warn(`迁移出站隔离规则失败`, zap.String(`name`, newName), zap.Error(err))
			return
		}
	}
	_ = removeEgressRules(engine, pid, policy.RuleTag)
	if err := egressRepo.Rename(containerrepo.EgressRenameParams{
		Engine:      engine,
		OldName:     policy.ContainerName,
		NewName:     newName,
		RuleTag:     newTag,
		ContainerID: strings.TrimSpace(inspect.ID),
		IPv4:        strings.Join(ips.v4, `,`),
		IPv6:        strings.Join(ips.v6, `,`),
	}); err != nil {
		logger.Warn(`迁移出站隔离策略记录失败`, zap.String(`name`, newName), zap.Error(err))
	}
}

func (s *Service) applyExistingEgress(policy containerdata.EgressPolicy, target RuntimeTarget, inspect *container.InspectResponse) error {
	engine := defaultEgressEngine(target.Kind)
	if strings.Compare(engine, ``) == 0 {
		engine = defaultEgressEngine(policy.Engine)
	}
	tag := strings.TrimSpace(policy.RuleTag)
	if strings.Compare(tag, "") == 0 || !strings.HasPrefix(tag, egressRulePrefix) {
		tag = egressRuleTag(engine, policy.ContainerName)
	}
	if err := s.validateEgressTarget(target, inspect); err != nil {
		_ = removeEgressRules(engine, 0, tag)
		return err
	}
	ips := egressContainerIPs(inspect)
	pid := inspectPID(inspect)
	if err := ensureEgressPrerequisites(engine, pid, ips); err != nil {
		return err
	}
	if err := removeEgressRules(engine, pid, egressPolicyTags(&policy, engine, policy.ContainerName)...); err != nil {
		return err
	}
	if pid > 0 {
		if len(ips.all()) == 0 {
			return fmt.Errorf(`%w: 容器没有可用的 IP 地址`, ErrEgressUnsupported)
		}
		if err := addEgressRules(engine, pid, tag, ips); err != nil {
			_ = removeEgressRules(engine, pid, tag)
			return err
		}
	}
	policy.Engine = engine
	policy.ContainerID = strings.TrimSpace(inspect.ID)
	policy.RuleTag = tag
	policy.IPv4 = strings.Join(ips.v4, `,`)
	policy.IPv6 = strings.Join(ips.v6, `,`)
	return egressRepo.Upsert(&policy)
}
