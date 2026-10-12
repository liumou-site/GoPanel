// forward_svc.go 端口转发服务：后端选择、后端列表、内核转发开关。
package firewall

import (
	"strings"
	"sync"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ForwardService 端口转发管理服务。
//
// 端口转发独立于系统防火墙，仅由 iptables / nftables 承载；
// 自动探测时优先 nftables（独立表最干净），回退 iptables。
type ForwardService struct {
	mu     sync.Mutex // 保护后端探测
	runner *Runner    // 命令执行器（惰性创建）
}

// ForwardSvc 端口转发服务单例
var ForwardSvc = &ForwardService{}

// runnerLocked 返回命令执行器（惰性创建）
func (s *ForwardService) runnerLocked() *Runner {
	if s.runner == nil {
		s.runner = NewRunner()
	}
	return s.runner
}

// manager 解析转发后端（prefer 为空时自动探测：nftables → iptables）。
func (s *ForwardService) manager(prefer string) (ForwardManager, error) {
	runner := s.runnerLocked()
	if kind := strings.TrimSpace(prefer); kind != `` {
		m := newFwdManager(runner, kind)
		if m != nil && m.Present() {
			return m, nil
		}
		return nil, ErrNotAvailable
	}
	for _, kind := range []Backend{BackendNftables, BackendIptables} {
		m := newFwdManager(runner, string(kind))
		if m != nil && m.Present() {
			return m, nil
		}
	}
	return nil, ErrNotAvailable
}

// newFwdManager 按类型构造转发后端。
func newFwdManager(runner *Runner, kind string) ForwardManager {
	switch Backend(kind) {
	case BackendNftables:
		return &fwdNftables{runner: runner}
	case BackendIptables:
		return &fwdIptables{runner: runner}
	default:
		return nil
	}
}

// Backends 返回转发后端列表及当前环境是否已安装。
func (s *ForwardService) Backends() []*firewalldata.ForwardBackendOption {
	runner := s.runnerLocked()
	list := []*firewalldata.ForwardBackendOption{
		{Value: string(BackendNftables), Label: `nftables`, Present: (&fwdNftables{runner: runner}).Present()},
		{Value: string(BackendIptables), Label: `iptables`, Present: (&fwdIptables{runner: runner}).Present()},
	}
	return list
}

// ipForwardEnabled 读取内核 IPv4 转发开关。
func (s *ForwardService) ipForwardEnabled() bool {
	out, err := s.runnerLocked().Output(`sysctl`, `-n`, `net.ipv4.ip_forward`)
	return err == nil && strings.TrimSpace(out) == `1`
}

// enableIPForward 开启内核转发（运行时立即生效，并尝试持久化）。
func (s *ForwardService) enableIPForward() error {
	runner := s.runnerLocked()
	if _, err := runner.Output(`sysctl`, `-w`, `net.ipv4.ip_forward=1`); err != nil {
		return err
	}
	// 写入 /etc（本机），只读环境失败仅告警
	const persist = `echo 'net.ipv4.ip_forward=1' > /etc/sysctl.d/99-gopanel-forward.conf`
	if result, err := runner.Run(`sh`, `-c`, persist); err != nil || result.ExitCode != 0 {
		logger.Warn(`内核转发持久化失败（运行时已生效，重启后可能失效）`, zap.Error(err))
	}
	return nil
}
