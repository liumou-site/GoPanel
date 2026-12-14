// container_heal.go 容器健康自愈：策略持久化、后台巡检与自动重启。
//
// 只对显式开启策略的容器生效，默认关闭。每 30 秒 inspect 一次，健康状态为
// unhealthy 且容器仍在运行时重启；滑动窗口内超过次数上限就停止重启并记日志，
// 避免“重启风暴”。巡检不修改 Docker 自带 restart policy，二者互不覆盖。
package container

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

const (
	healScanInterval   = 30 * time.Second
	healInspectTimeout = 15 * time.Second
)

var (
	healStartOnce  sync.Once
	healAttemptsMu sync.Mutex
	healAttempts   = map[string][]time.Time{}
)

// GetContainerHealPolicy 读取指定容器的策略；未配置时返回默认关闭值。
func (s *Service) GetContainerHealPolicy(containerID, endpoint string) (containerdata.ContainerHealPolicy, error) {
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return containerdata.ContainerHealPolicy{}, err
	}
	list, err := containerrepo.HealPolicyList()
	if err != nil {
		return containerdata.ContainerHealPolicy{}, err
	}
	for _, item := range list {
		if strings.EqualFold(item.ContainerID, containerID) && strings.EqualFold(item.Endpoint, target.Endpoint) {
			return item, nil
		}
	}
	return containerdata.ContainerHealPolicy{
		ContainerID: containerID, Endpoint: target.Endpoint,
		Enabled: false, MaxRestarts: 3, WindowMinutes: 30,
	}, nil
}

// SetContainerHealPolicy 保存策略；启用前校验引擎健康检查能力。
func (s *Service) SetContainerHealPolicy(input containerdata.ContainerHealPolicy) (containerdata.ContainerHealPolicy, error) {
	id := strings.TrimSpace(input.ContainerID)
	if id == `` {
		return containerdata.ContainerHealPolicy{}, fmt.Errorf(`%w: 容器 ID 不能为空`, berrors.ErrInvalidInput)
	}
	target, err := resolveEngineTarget(input.Endpoint)
	if err != nil {
		return containerdata.ContainerHealPolicy{}, err
	}
	if input.Enabled {
		caps, err := s.EngineCapabilities(target.Kind, target.Endpoint)
		if err != nil {
			return containerdata.ContainerHealPolicy{}, err
		}
		if f, ok := caps.Features[containerdata.CapContainerHealth]; !ok || !f.Enabled {
			reason := `当前引擎不支持健康检查`
			if f.Reason != `` {
				reason = f.Reason
			}
			return containerdata.ContainerHealPolicy{}, fmt.Errorf(`%w: %s`, berrors.ErrInvalidInput, reason)
		}
	}
	maxRestarts := input.MaxRestarts
	if maxRestarts <= 0 {
		maxRestarts = 3
	}
	if maxRestarts > 20 {
		return containerdata.ContainerHealPolicy{}, fmt.Errorf(`%w: 窗口内最多重启 20 次`, berrors.ErrInvalidInput)
	}
	window := input.WindowMinutes
	if window <= 0 {
		window = 30
	}
	if window > 1440 {
		return containerdata.ContainerHealPolicy{}, fmt.Errorf(`%w: 统计窗口最长 1440 分钟`, berrors.ErrInvalidInput)
	}
	policy := containerdata.ContainerHealPolicy{
		ContainerID: id, Endpoint: target.Endpoint, Enabled: input.Enabled,
		MaxRestarts: maxRestarts, WindowMinutes: window, UpdatedAt: time.Now().Unix(),
	}
	if err := containerrepo.HealPolicySave(policy); err != nil {
		return containerdata.ContainerHealPolicy{}, err
	}
	return policy, nil
}

// StartAutoHeal 启动后台巡检（进程内只启动一次）。
func (s *Service) StartAutoHeal() {
	healStartOnce.Do(func() {
		go s.autoHealLoop()
	})
}

func (s *Service) autoHealLoop() {
	ticker := time.NewTicker(healScanInterval)
	defer ticker.Stop()
	// 启动后稍等，避免与服务初始化抢引擎探测。
	time.Sleep(10 * time.Second)
	s.healOnce()
	for range ticker.C {
		s.healOnce()
	}
}

func (s *Service) healOnce() {
	policies, err := containerrepo.HealPolicyList()
	if err != nil {
		logger.Error(`读取容器自愈策略失败`, zap.Error(err))
		return
	}
	for _, policy := range policies {
		if !policy.Enabled {
			continue
		}
		s.healContainer(policy)
	}
}

func (s *Service) healContainer(policy containerdata.ContainerHealPolicy) {
	key := policy.Endpoint + `#` + policy.ContainerID
	if !healBudgetAvailable(key, policy.MaxRestarts, policy.WindowMinutes) {
		logger.Warn(`容器自愈达到窗口上限，跳过本轮`,
			zap.String(`container`, policy.ContainerID), zap.String(`endpoint`, policy.Endpoint))
		return
	}
	cli, err := newClientAt(policy.Endpoint)
	if err != nil {
		logger.Warn(`创建引擎客户端失败（自愈）`, zap.String(`endpoint`, policy.Endpoint), zap.Error(err))
		return
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), healInspectTimeout)
	defer cancel()
	result, err := cli.ContainerInspect(ctx, policy.ContainerID, client.ContainerInspectOptions{})
	if err != nil {
		logger.Warn(`读取容器健康状态失败`, zap.String(`container`, policy.ContainerID), zap.Error(err))
		return
	}
	state := result.Container.State
	if !state.Running || state.Health == nil || !strings.EqualFold(string(state.Health.Status), `unhealthy`) {
		return
	}
	timeout := 30
	restartCtx, restartCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer restartCancel()
	if _, err := cli.ContainerRestart(restartCtx, policy.ContainerID, client.ContainerRestartOptions{Timeout: &timeout}); err != nil {
		logger.Error(`健康异常自动重启失败`,
			zap.String(`container`, policy.ContainerID), zap.Error(err))
		return
	}
	recordHealAttempt(key)
	logger.Info(`容器健康异常，已自动重启`,
		zap.String(`container`, policy.ContainerID),
		zap.String(`endpoint`, policy.Endpoint),
		zap.String(`health`, string(state.Health.Status)))
}

func healBudgetAvailable(key string, maxRestarts, windowMinutes int) bool {
	healAttemptsMu.Lock()
	defer healAttemptsMu.Unlock()
	cutoff := time.Now().Add(-time.Duration(windowMinutes) * time.Minute)
	attempts := healAttempts[key]
	kept := attempts[:0]
	for _, at := range attempts {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	healAttempts[key] = kept
	return len(kept) < maxRestarts
}

func recordHealAttempt(key string) {
	healAttemptsMu.Lock()
	defer healAttemptsMu.Unlock()
	healAttempts[key] = append(healAttempts[key], time.Now())
}
