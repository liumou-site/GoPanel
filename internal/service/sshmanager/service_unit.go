// service_unit.go SSH systemd 单元探测：候选收集、实际使用单元的选择。
// 与 service.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 服务状态查询见 service.go，重启 / 重载见 service_lifecycle.go。
package sshmanager

import (
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// serviceCandidates 收集目标环境中实际存在的 SSH systemd 单元名（ssh / sshd）
func (s *Service) serviceCandidates() []string {
	var names []string
	for _, unit := range []string{`ssh`, `sshd`} {
		for _, dir := range systemdUnitDirs {
			if _, err := os.Stat(s.resolve(filepath.Join(dir, unit+`.service`))); err == nil {
				names = append(names, unit)
				break
			}
		}
	}
	return names
}

// serviceName 探测 SSH 服务名（Debian 系为 ssh，其余为 sshd）。
// ssh 与 sshd 单元并存时以实际运行的进程归属为准：systemd 通过 MainPID 记录
// 进程归属，静态按单元文件存在性判断可能选中并未运行的单元，导致状态与重启
// 操作作用在错误的服务上。
func (s *Service) serviceName() string {
	cands := s.serviceCandidates()
	if len(cands) < 2 {
		if len(cands) == 1 {
			return cands[0]
		}
		return `sshd`
	}
	if s.hasSystemd() {
		return selectServiceUnit(cands,
			func(unit string) (string, bool) {
				out, err := s.run(`systemctl`, `show`, `-p`, `MainPID`, `--value`, unit+`.service`)
				return strings.TrimSpace(out), err == nil
			},
			func(unit string) bool {
				out, err := s.run(`systemctl`, `is-enabled`, unit+`.service`)
				return err == nil && strings.Compare(strings.TrimSpace(out), `enabled`) == 0
			})
	}
	return cands[0]
}

// selectServiceUnit 从多个候选单元中选出实际使用的单元：
// 优先正在运行（MainPID 非 0）的单元，其次开机自启（enabled）的单元，兜底首个候选。
func selectServiceUnit(cands []string, mainPID func(unit string) (string, bool), isEnabled func(unit string) bool) string {
	for _, unit := range cands {
		if pid, ok := mainPID(unit); ok && strings.Compare(pid, ``) != 0 && strings.Compare(pid, `0`) != 0 {
			return unit
		}
	}
	for _, unit := range cands {
		if isEnabled(unit) {
			return unit
		}
	}
	return cands[0]
}

// ServiceName 导出自动探测到的 SSH 服务名（守护模块用于状态展示与自定义值比对）。
func (s *Service) ServiceName() string {
	return s.serviceName()
}

// hasSystemd 是否具备 systemctl
func (s *Service) hasSystemd() bool {
	return s.commandExists(`systemctl`)
}

// commandExists 判断本机是否存在可执行命令
func (s *Service) commandExists(name string) bool {
	return strings.Compare(gcsexec.LookPath(name), ``) != 0
}
