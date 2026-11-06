// boot.go 面板启动（设备重启后）的自动检查挂载。
//
// 需求口径：每次设备重启之后，先检查远程主机是否连接正常、远程目录是否存在；
// 存在则挂载，不存在则**不要挂载**，并把原因记录到挂载列表。
// 面板以 systemd 开机自启，面板启动即设备重启后的触发点：
// 这里对全部「启用 + 开机自动挂载」的配置逐条执行 检查 → 按需挂载，
// 结论（含不挂载的原因）经 UpdateStatus 落库，SSHFS 挂载页直接展示。
package sshfs

import (
	"context"
	"fmt"

	sshfs "cnb.cool/liuyi178/sshfs-go/sdk"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/repository/sshfsmount"

	"go.uber.org/zap"
)

// BootCheckAll 启动检查入口（阻塞执行，调用方放 goroutine）：
// 逐条串行处理，单条失败不影响其他条目。返回逐条结论文案（供日志与站内通知）。
// 检查口径：远程主机连通（TCP + SSH 认证）且远程目录存在才挂载；
// 任一环节不通过都不挂载，原因经 UpdateStatus 落库并推送通知中心。
func (s *Service) BootCheckAll(ctx context.Context) []string {
	list, err := s.repo.List()
	if err != nil {
		return []string{fmt.Sprintf(`读取 SSHFS 挂载配置失败，跳过开机检查: %v`, err)}
	}
	logs := make([]string, 0, len(list))
	for _, m := range list {
		if !m.Enabled || !m.AutoMount {
			continue
		}
		logs = append(logs, s.bootCheckOne(ctx, m))
	}
	return logs
}

// bootCheckOne 单条配置的开机检查挂载：
//   - 已处于挂载状态（重启前残留等）：状态记 mounted，不重复挂载；
//   - 检查通过：执行挂载，成功记「开机检查通过，已自动挂载」；
//   - 检查不通过（主机连不上 / SSH 认证失败 / 远程目录不存在等）：
//     **不挂载**，状态 unmounted，原因以「开机检查未挂载：」前缀落库。
func (s *Service) bootCheckOne(ctx context.Context, m *sshfsdata.Mount) string {
	if mounted, err := sshfs.IsMounted(m.MountPoint); err == nil && mounted {
		_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusMounted, Reason: `开机检查：已处于挂载状态`, CheckedAt: nowSec(), MountedAt: m.MountedAt})
		return fmt.Sprintf(`[%s] 已挂载，跳过`, m.Name)
	}
	auth, err := SDKAuth(m)
	if err != nil {
		reason := `开机检查未挂载：` + err.Error()
		_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusUnmounted, Reason: reason, CheckedAt: nowSec(), MountedAt: 0})
		return fmt.Sprintf(`[%s] %s`, m.Name, reason)
	}
	res := sshfs.Check(ctx, SDKTarget(m), auth)
	if !res.OK {
		reason := `开机检查未挂载：` + res.FailReason()
		_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusUnmounted, Reason: reason, CheckedAt: nowSec(), MountedAt: 0})
		logger.Info(`SSHFS 开机检查未挂载`, zap.Uint(`id`, m.Id), zap.String(`name`, m.Name), zap.String(`reason`, res.FailReason()))
		notifyBootSkipped(m.Name, res.FailReason())
		return fmt.Sprintf(`[%s] %s`, m.Name, reason)
	}
	if err := sshfs.Mount(ctx, SDKTarget(m), auth); err != nil {
		reason := `开机检查未挂载：` + err.Error()
		_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusUnmounted, Reason: reason, CheckedAt: nowSec(), MountedAt: 0})
		logger.Warn(`SSHFS 开机挂载失败`, zap.Uint(`id`, m.Id), zap.String(`name`, m.Name), zap.Error(err))
		return fmt.Sprintf(`[%s] %s`, m.Name, reason)
	}
	now := nowSec()
	_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusMounted, Reason: `开机检查通过，已自动挂载`, CheckedAt: now, MountedAt: now})
	logger.Info(`SSHFS 开机自动挂载成功`, zap.Uint(`id`, m.Id), zap.String(`name`, m.Name))
	notifyBootMounted(m.Name, m.MountPoint)
	return fmt.Sprintf(`[%s] 开机检查通过，已自动挂载`, m.Name)
}
