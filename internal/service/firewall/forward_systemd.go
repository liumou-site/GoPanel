// forward_systemd.go systemd unit 引擎：机器重启自恢复的首选模式。
//
// 每条规则一个 unit（gopanel-fwd-<uuid>.service）：systemd 负责重启自愈
// （Restart=always）与开机恢复（WantedBy=multi-user.target），比面板自己
// 守护更可靠。无 systemd 的环境（容器 / 轻量系统）由 forward_socat.go 的
// 面板托管兜底，界面标注当前模式，不让用户误以为重启一定恢复。
package firewall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// systemdUnitDir unit 文件目录。
const systemdUnitDir = `/etc/systemd/system`

// systemdRunDir systemd 运行时标记目录（判断「是否真的由 systemd init」）。
const systemdRunDir = `/run/systemd/system`

// systemdUnitPrefix unit 名前缀（与面板其他资产区分）。
const systemdUnitPrefix = `gopanel-fwd-`

// systemdUnitName 规则对应的 unit 名。
func systemdUnitName(uuid string) string { return systemdUnitPrefix + uuid }

// systemdUnitPath unit 文件路径。
func systemdUnitPath(uuid string) string {
	return filepath.Join(systemdUnitDir, systemdUnitName(uuid)+`.service`)
}

// systemdPresent 是否具备 systemd（二进制 + 运行时目录双条件）。
func (s *ForwardService) systemdPresent() bool {
	if !s.runnerLocked().Exists(`systemctl`) {
		return false
	}
	info, err := os.Stat(systemdRunDir)
	return err == nil && info != nil && info.IsDir()
}

// systemdUnitContent 生成 unit 文件内容（纯函数）。
//
// Description 只放已校验字段；备注可能含换行/控制字符，先剥离再拼接，
// 防止把 unit 文件结构写坏（unit 是 root 权限文件，注入面必须收死）。
func systemdUnitContent(binPath string, m *firewalldata.PortForwardRecord) string {
	remark := strings.NewReplacer("\n", ` `, "\r", ` `).Replace(strings.TrimSpace(m.Remark))
	desc := fmt.Sprintf(`GoPanel port forward %s/%s -> %s`, m.Protocol, m.SrcPort, dstHostPort(specOfRecord(m)))
	if strings.Compare(remark, ``) != 0 {
		desc += ` (` + remark + `)`
	}
	execStart := socatCommandLine(binPath, specOfRecord(m))
	return `[Unit]
Description=` + desc + `
After=network.target

[Service]
Type=simple
ExecStart=` + execStart + `
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
`
}

// systemdWriteUnit 写 unit 并 daemon-reload（幂等）。
func (s *ForwardService) systemdWriteUnit(m *firewalldata.PortForwardRecord) error {
	bin, err := s.socatPath()
	if err != nil {
		return err
	}
	path := systemdUnitPath(m.Uuid)
	// #nosec G306 -- unit 文件按 systemd 惯例 0644（内容不含敏感信息：
	// socat 命令行里的目标地址由用户自填，令牌类数据不进 unit）
	if err := os.WriteFile(path, []byte(systemdUnitContent(bin, m)), 0o644); err != nil {
		return fmt.Errorf(`写入 unit 文件失败: %v`, err)
	}
	if _, err := s.runnerLocked().Output(`systemctl`, `daemon-reload`); err != nil {
		return fmt.Errorf(`systemctl daemon-reload 失败: %v`, err)
	}
	return nil
}

// systemdEnable enable --now（写入即启动）。
func (s *ForwardService) systemdEnable(m *firewalldata.PortForwardRecord) error {
	if err := s.systemdWriteUnit(m); err != nil {
		return err
	}
	if _, err := s.runnerLocked().Output(`systemctl`, `enable`, `--now`, systemdUnitName(m.Uuid)); err != nil {
		return fmt.Errorf(`启用 unit 失败: %v`, err)
	}
	return nil
}

// systemdStop disable --now 并删除 unit 文件（幂等，缺失忽略）。
func (s *ForwardService) systemdStop(m *firewalldata.PortForwardRecord) error {
	unit := systemdUnitName(m.Uuid)
	// Output 在退出码非零时报错：unit 不存在（已停用 / 手工删过）时
	// `disable --now` 会以非零退出，这条正常分支按幂等语义忽略；但
	// 「systemctl 不可用 / 超时」会让这次停用压根没执行，必须留痕——
	// 否则界面显示已停止、进程其实还在监听。
	if _, err := s.runnerLocked().Output(`systemctl`, `disable`, `--now`, unit); err != nil {
		systemdStopError(err)
	}
	if err := os.Remove(systemdUnitPath(m.Uuid)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`删除 unit 文件失败: %v`, err)
	}
	if _, err := s.runnerLocked().Output(`systemctl`, `daemon-reload`); err != nil {
		return fmt.Errorf(`systemctl daemon-reload 失败: %v`, err)
	}
	return nil
}

// systemdStopError 记录停用 unit 时除「unit 不存在」以外的失败。
//
// systemctl 在 unit 未加载时返回 exitcode 1 与 `Unit xxx.service not loaded.`，
// 属于幂等删除的正常分支；其余错误（systemd 不可用、超时）说明这次停用压根
// 没执行，必须留痕，否则界面上「已停止」与实际的进程状态可以长期不一致。
func systemdStopError(err error) {
	if strings.Contains(err.Error(), `not loaded`) || strings.Contains(err.Error(), `not found`) {
		return
	}
	logger.Warn(`停用端口转发 unit 失败`, zap.Error(err))
}

// systemdActive unit 是否处于活动状态。
func (s *ForwardService) systemdActive(m *firewalldata.PortForwardRecord) bool {
	out, err := s.runnerLocked().Output(`systemctl`, `is-active`, systemdUnitName(m.Uuid))
	return err == nil && strings.Compare(strings.TrimSpace(out), `active`) == 0
}
