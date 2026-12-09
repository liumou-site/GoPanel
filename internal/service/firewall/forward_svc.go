// forward_svc.go 端口转发服务：socat 引擎编排与启动恢复。
//
// 旧版 ForwardService 的职责是「在 iptables/nftables 两种 nat 后端之间
// 探测选择」（manager()）。socat 方案下引擎固定：每条规则要么是 systemd
// unit（首选，机器重启自恢复），要么是面板托管的 socat 进程（无 systemd
// 环境兜底）；选择逻辑按环境在 Add 时一次性决定，落库为 persist_mode。
package firewall

import (
	"strings"
	"sync"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	fwdrepo "cnb.cool/liumou178/GoPanel/internal/repository/firewall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ForwardService 端口转发管理服务。
type ForwardService struct {
	mu     sync.Mutex    // 保护写操作串行与后端探测
	runner *Runner       // 命令执行器（惰性创建）
	repo   *fwdrepo.Repo // 规则仓储（惰性创建）

	// portStates 源端口状态检测缓存（后台循环写、列表读，见 forward_monitor.go）
	portStates portProbeCache
}

// ForwardSvc 端口转发服务单例
var ForwardSvc = &ForwardService{}

// runnerLocked 返回命令执行器（惰性创建）。
func (s *ForwardService) runnerLocked() *Runner {
	if s.runner == nil {
		s.runner = NewRunner()
	}
	return s.runner
}

// repoLocked 返回规则仓储（惰性创建）。
func (s *ForwardService) repoLocked() *fwdrepo.Repo {
	if s.repo == nil {
		s.repo = fwdrepo.New()
	}
	return s.repo
}

// preferPersistMode 决定新规则的恢复方式：有 systemd 优先 unit，否则面板托管。
func (s *ForwardService) preferPersistMode() string {
	if s.systemdPresent() {
		return firewalldata.PersistSystemd
	}
	return firewalldata.PersistPanel
}

// startRule 把一条规则拉到运行态（按 persist_mode 分流），并回写运行态。
//
// 幂等：已在运行直接返回 nil；systemd 模式写 unit 再 enable --now，
// 兜底模式直接拉起 socat 进程并记录 pid（存活判定与停止都靠它）。
func (s *ForwardService) startRule(m *firewalldata.PortForwardRecord) error {
	if s.ruleRunning(m) {
		return nil
	}
	if strings.Compare(m.PersistMode, firewalldata.PersistSystemd) == 0 {
		err := s.systemdEnable(m)
		return s.saveRuntime(m, err, 0)
	}
	pid, err := s.startSocat(m)
	return s.saveRuntime(m, err, pid)
}

// saveRuntime 回写运行态（启动成功清错误，失败留原因）。
func (s *ForwardService) saveRuntime(m *firewalldata.PortForwardRecord, startErr error, pid int) error {
	lastErr := ``
	if startErr != nil {
		lastErr = startErr.Error()
		pid = 0 // 启动失败不存在可用 pid（socat 已退出或从未起来）
	}
	if err := s.repoLocked().UpdateRuntime(&firewalldata.RuntimeUpdate{
		Uuid: m.Uuid, Enabled: true, PID: pid, LastError: lastErr,
		UnitName: m.UnitName, PersistMode: m.PersistMode,
	}); err != nil && startErr == nil {
		return err
	}
	return startErr
}

// stopRule 把一条规则退出运行态（保留存档；按 persist_mode 分流）。
func (s *ForwardService) stopRule(m *firewalldata.PortForwardRecord) error {
	if strings.Compare(m.PersistMode, firewalldata.PersistSystemd) == 0 {
		return s.systemdStop(m)
	}
	return s.stopSocat(m.PID)
}

// ruleRunning 规则当前是否处于运行态。
func (s *ForwardService) ruleRunning(m *firewalldata.PortForwardRecord) bool {
	if strings.Compare(m.PersistMode, firewalldata.PersistSystemd) == 0 {
		return s.systemdActive(m)
	}
	return socatAlive(m.PID)
}

// Recover 面板启动时的转发恢复（由 routes.go 在周期任务处调用）。
//
// 语义：DB 里 enabled=true 的一律拉到运行态（systemd 自愈 + 兜底重拉），
// enabled=false 的确保停止（面板重启前停用的规则不会被悄悄带回来）。
// 逐条独立处理：一条失败只记它的 last_error，不影响其他规则与面板启动。
func (s *ForwardService) Recover() {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.repoLocked().List()
	if err != nil {
		logger.Warn(`端口转发恢复失败：读取规则存档出错`, zap.Error(err))
		return
	}
	for _, m := range rows {
		s.recoverOne(m)
	}
}

// recoverOne 恢复单条规则。
func (s *ForwardService) recoverOne(m *firewalldata.PortForwardRecord) {
	if !m.Enabled {
		if m.PID > 0 && strings.Compare(m.PersistMode, firewalldata.PersistPanel) == 0 {
			_ = s.stopSocat(m.PID)
			_ = s.repoLocked().UpdateRuntime(&firewalldata.RuntimeUpdate{
				Uuid: m.Uuid, Enabled: false, PID: 0, LastError: ``,
				UnitName: m.UnitName, PersistMode: m.PersistMode,
			})
		}
		return
	}
	if s.ruleRunning(m) {
		return // 已在运行（systemd 自愈或面板重启前未退出的 socat）
	}
	if err := s.startRule(m); err != nil {
		logger.Warn(`端口转发规则恢复失败`,
			zap.String(`uuid`, m.Uuid), zap.String(`src_port`, m.SrcPort), zap.Error(err))
		return
	}
	logger.Info(`端口转发规则已恢复`,
		zap.String(`uuid`, m.Uuid), zap.String(`src_port`, m.SrcPort))
}
