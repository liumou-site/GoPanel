// service.go runner-go 免源码部署接入：注册、心跳、任务领取与状态查询。
package runnerdeploy

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// Svc 单例服务。
var Svc = &Service{}

// Service 管理面板与 runner-go 管理端的连接循环。
type Service struct {
	mu            sync.Mutex
	running       bool
	cancel        context.CancelFunc
	status        settingsdata.RunnerLinkStatus
	currentCancel context.CancelFunc
	prevToken     string
}

type registerInfo struct {
	client         *agentClient
	heartbeatEvery time.Duration
	pollEvery      time.Duration
	runnerID       uint
	token          string
}

// Status 返回当前接入状态（合并设置与本地状态）。
func (s *Service) Status() settingsdata.RunnerLinkStatus {
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	cfg := LoadSettings()
	state := loadState()
	st.Enabled = cfg.Enabled
	st.RunnerID = state.RunnerID
	st.Registered = state.RunnerID != 0 && len(state.Token) != 0
	if !cfg.Enabled {
		st.Connected = false
		if len(st.State) == 0 || st.State == `running` || st.State == `idle` {
			st.State = `disabled`
		}
	}
	return st
}

// Restart 按当前设置重启连接循环（保存设置或启动时调用）。
func (s *Service) Restart() {
	cfg := LoadSettings()
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.running = false
	s.mu.Unlock()
	if !cfg.Enabled || len(strings.TrimSpace(cfg.URL)) == 0 {
		s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
			st.State = `disabled`
			st.LastError = ``
			if !cfg.Enabled {
				st.Connected = false
			}
		})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()
	go s.run(ctx, cfg)
}

// StartIfEnabled 面板启动时按设置自动恢复接入（未启用则跳过）。
func StartIfEnabled() {
	cfg := LoadSettings()
	if cfg.Enabled && len(strings.TrimSpace(cfg.URL)) != 0 {
		Svc.Restart()
	}
}

func (s *Service) setStatus(fn func(st *settingsdata.RunnerLinkStatus)) {
	s.mu.Lock()
	fn(&s.status)
	s.mu.Unlock()
}

func (s *Service) run(ctx context.Context, cfg settingsdata.RunnerLinkSettings) {
	for ctx.Err() == nil {
		info, err := s.ensureRegistered(ctx, cfg)
		if err != nil {
			s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
				st.State = `error`
				st.Connected = false
				st.LastError = err.Error()
			})
			if !sleepContext(ctx, 15*time.Second) {
				return
			}
			continue
		}
		s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
			st.State = `idle`
			st.LastError = ``
			st.Connected = true
		})
		s.runSession(ctx, cfg, info)
		if !sleepContext(ctx, 5*time.Second) {
			return
		}
	}
}

func (s *Service) runSession(ctx context.Context, cfg settingsdata.RunnerLinkSettings, info *registerInfo) {
	sessionCtx, sessionCancel := context.WithCancel(ctx)
	defer sessionCancel()
	go s.heartbeatLoop(sessionCtx, cfg, info)
	pollEvery := info.pollEvery
	if pollEvery <= 0 {
		pollEvery = 5 * time.Second
	}
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			job, err := info.client.claim(ctx)
			if err != nil {
				s.handleLinkError(err)
				return
			}
			if job == nil {
				continue
			}
			s.handleJob(ctx, info, job)
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *Service) handleLinkError(err error) {
	if err == nil {
		return
	}
	message := err.Error()
	if err == errUnauthorized {
		clearStateToken()
		message = `runner-go 接入令牌已失效，请在 runner-go 重新生成一次性接入令牌并保存`
	}
	s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
		st.Connected = false
		st.State = `error`
		st.LastError = message
	})
}

func (s *Service) heartbeatLoop(ctx context.Context, cfg settingsdata.RunnerLinkSettings, info *registerInfo) {
	interval := info.heartbeatEvery
	if interval <= 0 {
		interval = 20 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			current := s.status.CurrentRun
			s.mu.Unlock()
			currentRuns := 0
			if len(current) != 0 {
				currentRuns = 1
			}
			host, cpu, mem := hostProfile()
			res, err := info.client.heartbeat(ctx, heartbeatRequest{
				CurrentRuns: currentRuns, Version: panelVersion(), Address: host, Hostname: host,
				OS: runtime.GOOS, Arch: runtime.GOARCH, Tags: cfg.Tags,
				Capabilities: settingsdata.RunnerLinkCapabilities, CPUCores: cpu, MemoryMB: mem,
			})
			if err != nil {
				if err == errUnauthorized {
					clearStateToken()
				}
				s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
					st.Connected = false
					st.LastError = err.Error()
				})
				continue
			}
			s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
				st.LastHeartbeat = time.Now().Unix()
				st.Connected = true
				st.LastError = ``
			})
			for _, cancelID := range res.CancelRunIDs {
				s.cancelRunIfMatch(ctx, cancelID)
			}
		}
	}
}

func (s *Service) cancelRunIfMatch(_ context.Context, runID uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(s.status.CurrentRun, fmt.Sprintf(`#%d`, runID)) && s.currentCancel != nil {
		s.currentCancel()
	}
}

func (s *Service) ensureRegistered(ctx context.Context, cfg settingsdata.RunnerLinkSettings) (*registerInfo, error) {
	client, err := newAgentClient(cfg.URL, cfg.InsecureSkipVerify)
	if err != nil {
		return nil, err
	}
	state := loadState()
	interval := &registerInfo{client: client, heartbeatEvery: 20 * time.Second, pollEvery: 5 * time.Second}
	if len(state.Token) != 0 && state.RunnerID != 0 {
		client.setToken(state.Token)
		interval.runnerID, interval.token = state.RunnerID, state.Token
		return interval, nil
	}
	if len(strings.TrimSpace(cfg.EnrollmentToken)) == 0 {
		return nil, fmt.Errorf(`尚未填写 runner-go 一次性接入令牌`)
	}
	s.setStatus(func(st *settingsdata.RunnerLinkStatus) { st.State = `registering` })
	host, cpu, mem := hostProfile()
	s.mu.Lock()
	prevToken := s.prevToken
	s.prevToken = ``
	s.mu.Unlock()
	res, err := client.register(ctx, registerRequest{
		RegistrationToken: cfg.EnrollmentToken, PreviousToken: prevToken, Name: cfg.Name, Tags: cfg.Tags,
		Capabilities: settingsdata.RunnerLinkCapabilities, Capacity: cfg.Capacity,
		CPUCores: cpu, MemoryMB: mem, Version: panelVersion(), Address: host,
		Hostname: host, OS: runtime.GOOS, Arch: runtime.GOARCH,
	})
	if err != nil {
		return nil, fmt.Errorf(`注册到 runner-go 失败: %w`, err)
	}
	state = settingsdata.RunnerLinkState{RunnerID: res.RunnerID, Token: res.Token, RegisteredAt: time.Now().Unix()}
	if err := saveState(state); err != nil {
		return nil, err
	}
	client.setToken(res.Token)
	interval.runnerID, interval.token = res.RunnerID, res.Token
	if res.HeartbeatIntervalSec > 0 {
		interval.heartbeatEvery = time.Duration(res.HeartbeatIntervalSec) * time.Second
	}
	if res.PollIntervalSec > 0 {
		interval.pollEvery = time.Duration(res.PollIntervalSec) * time.Second
	}
	return interval, nil
}
