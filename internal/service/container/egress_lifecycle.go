// egress_lifecycle.go 容器生命周期与规则对账（启停 / 删除 / 改名后的策略同步）。
package container

import (
	"context"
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
	target, inspect, err := s.inspectDockerForEgress(ref)
	if err != nil {
		logger.Warn(`同步出站隔离时读取容器失败`, zap.String(`id`, ref), zap.Error(err))
		return
	}
	policy, err := egressRepo.Find(egressEngineDocker, egressContainerName(inspect))
	if err != nil || policy == nil {
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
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
	_ = removeEgressRules(policy.RuleTag)
	_ = egressRepo.DeleteByID(policy.ID)
}

// DropContainerEgress 容器删除后清理策略与规则（按 ID 或名称兜底）。
func (s *Service) DropContainerEgress(ref string) {
	policy, err := egressRepo.FindByContainerID(ref)
	if err == nil && policy != nil {
		_ = removeEgressRules(policy.RuleTag)
		_ = egressRepo.DeleteByID(policy.ID)
		return
	}
	target, inspect, err := s.inspectDockerForEgress(ref)
	if err != nil {
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	name := egressContainerName(inspect)
	policy, err = egressRepo.Find(egressEngineDocker, name)
	if err == nil && policy != nil {
		_ = removeEgressRules(policy.RuleTag)
		_ = egressRepo.Delete(egressEngineDocker, name)
	}
}

// RenameContainerEgress 容器改名后迁移策略，避免规则备注与策略名失配。
func (s *Service) RenameContainerEgress(ref, newName string) {
	policy, err := egressRepo.FindByContainerID(ref)
	if err != nil || policy == nil {
		return
	}
	if policy.ContainerName == newName {
		return
	}
	oldTag := policy.RuleTag
	_ = removeEgressRules(oldTag)
	target, inspect, err := s.inspectDockerForEgress(newName)
	if err != nil {
		logger.Warn(`迁移出站隔离策略失败`, zap.String(`name`, newName), zap.Error(err))
		return
	}
	if !isLocalEgressEndpoint(target.Endpoint) {
		return
	}
	newTag := egressRuleTag(newName)
	ips := egressContainerIPs(inspect)
	if inspectRunning(inspect) {
		if err := addEgressRules(newTag, ips); err != nil {
			logger.Warn(`迁移出站隔离规则失败`, zap.String(`name`, newName), zap.Error(err))
			return
		}
	}
	if err := egressRepo.Rename(containerrepo.EgressRenameParams{
		Engine:      egressEngineDocker,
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
	if target.Kind != egressEngineDocker {
		return nil
	}
	tag := policy.RuleTag
	if tag == "" || !strings.HasPrefix(tag, egressRulePrefix) {
		tag = egressRuleTag(policy.ContainerName)
	}
	if err := s.ensureEgressSupported(inspect); err != nil {
		_ = removeEgressRules(tag)
		return err
	}
	ips := egressContainerIPs(inspect)
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if err := validateEgressNetworks(context.Background(), cli, inspect); err != nil {
		_ = removeEgressRules(tag)
		return err
	}
	if err := ensureFirewallTools(ips); err != nil {
		return err
	}
	_ = removeEgressRules(tag)
	if inspectRunning(inspect) {
		if len(ips.all()) == 0 {
			return fmt.Errorf(`%w: 容器没有可用的 IP 地址`, ErrEgressUnsupported)
		}
		if err := addEgressRules(tag, ips); err != nil {
			_ = removeEgressRules(tag)
			return err
		}
	}
	policy.ContainerID = strings.TrimSpace(inspect.ID)
	policy.RuleTag = tag
	policy.IPv4 = strings.Join(ips.v4, `,`)
	policy.IPv6 = strings.Join(ips.v6, `,`)
	return egressRepo.Upsert(&policy)
}
