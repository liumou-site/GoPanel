// Package sshfs SSHFS 挂载管理的业务服务：配置 CRUD、检查 / 挂载 / 卸载与
// 状态落库。底层执行能力全部来自 SDK（cnb.cool/liuyi178/sshfs-go/sdk），
// 本服务只负责编排与「原因」的持久化——SSHFS 挂载页展示的状态 / 原因
// 即这里的落库值。
//
// 密码托管：password 认证的 SSH 密码经面板统一密钥体系加密落库
// （secret.ContextSSHFSMountCredential），接口不回传明文。
package sshfs

import (
	"context"
	"fmt"
	"time"

	sshfs "cnb.cool/liuyi178/sshfs-go/sdk"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/repository/sshfsmount"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"go.uber.org/zap"
)

// Service SSHFS 挂载管理服务。
type Service struct {
	repo *sshfsmount.Repo
}

// Svc 服务单例（主机管理 SSHFS 挂载页与启动钩子共用）。
var Svc = New(sshfsmount.New())

// New 创建服务。
func New(repo *sshfsmount.Repo) *Service { return &Service{repo: repo} }

// nowSec 当前 Unix 秒
func nowSec() int64 { return time.Now().Unix() }

// decryptPassword 解密 SSH 密码（空值原样返回；解密失败给可读错误）
func decryptPassword(stored string) (string, error) {
	return secret.Decrypt(stored, secret.ContextSSHFSMountCredential)
}

// List 列出全部配置：先把每条的 Status 与本机真实挂载状态对齐（用户在系统里
// 手工 fusermount 后列表不撒谎），Reason 保留最近一次检查 / 操作结论。
func (s *Service) List() ([]*sshfsdata.Mount, error) {
	list, err := s.repo.List()
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		mounted, merr := sshfs.IsMounted(m.MountPoint)
		if merr != nil {
			continue
		}
		status := sshfsdata.StatusUnmounted
		if mounted {
			status = sshfsdata.StatusMounted
		}
		if m.Status != status {
			_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: status, Reason: m.Reason, CheckedAt: m.CheckedAt, MountedAt: m.MountedAt})
			m.Status = status
		}
	}
	return list, nil
}

// SDKTarget 换算为 SDK 挂载目标
func SDKTarget(m *sshfsdata.Mount) sshfs.Target {
	return sshfs.Target{
		Host: m.Host, Port: m.Port, User: m.User,
		RemoteDir: m.RemoteDir, MountPoint: m.MountPoint,
		Options: splitOptions(m.Options),
	}
}

// SDKAuth 换算为 SDK 认证参数（密码认证时解密托管密文）。
func SDKAuth(m *sshfsdata.Mount) (sshfs.Auth, error) {
	auth := sshfs.Auth{Mode: sshfs.AuthMode(m.AuthMode), KeyPath: m.KeyPath}
	if m.AuthMode == string(sshfs.AuthPassword) {
		plain, err := decryptPassword(m.Password)
		if err != nil {
			return auth, fmt.Errorf(`解密挂载密码失败: %v`, err)
		}
		auth.Password = plain
	}
	return auth, nil
}

// Check 执行检查（不挂载）：结论写入 Reason，Status 对齐真实挂载状态。
// 这是「挂载列表显示原因」的直接数据来源之一；分步明细一并返回供接口层
// 透传给前端（steps 原文展示，前端不改写）。
func (s *Service) Check(ctx context.Context, id uint) (*sshfsdata.Mount, sshfs.CheckResult, error) {
	m, err := s.repo.Get(id)
	if err != nil {
		return nil, sshfs.CheckResult{}, err
	}
	auth, err := SDKAuth(m)
	if err != nil {
		return nil, sshfs.CheckResult{}, err
	}
	res := sshfs.Check(ctx, SDKTarget(m), auth)
	m, err = s.saveResult(m, res, ``, nowSec())
	if err != nil {
		return nil, res, err
	}
	return m, res, nil
}

// Mount 挂载：SDK 内部先检查（主机不通 / 远程目录不存在等直接失败），
// 通过后执行 sshfs。成功 / 失败结论全部落库（Status + Reason）。
func (s *Service) Mount(ctx context.Context, id uint) (*sshfsdata.Mount, error) {
	m, err := s.repo.Get(id)
	if err != nil {
		return nil, err
	}
	auth, err := SDKAuth(m)
	if err != nil {
		return nil, err
	}
	now := nowSec()
	if err := sshfs.Mount(ctx, SDKTarget(m), auth); err != nil {
		if uerr := s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusUnmounted, Reason: err.Error(), CheckedAt: now, MountedAt: 0}); uerr != nil {
			return nil, uerr
		}
		m.Status, m.Reason, m.CheckedAt = sshfsdata.StatusUnmounted, err.Error(), now
		logger.Warn(`SSHFS 挂载失败`, zap.Uint(`id`, id), zap.String(`reason`, err.Error()))
		return m, err
	}
	logger.Info(`SSHFS 挂载成功`, zap.Uint(`id`, id), zap.String(`name`, m.Name), zap.String(`mount_point`, m.MountPoint))
	return s.saveResult(m, sshfs.CheckResult{OK: true}, `挂载成功`, now)
}

// Unmount 卸载并落库结论。
func (s *Service) Unmount(id uint) (*sshfsdata.Mount, error) {
	m, err := s.repo.Get(id)
	if err != nil {
		return nil, err
	}
	now := nowSec()
	if err := sshfs.Unmount(m.MountPoint, false); err != nil {
		_ = s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: sshfsdata.StatusMounted, Reason: `卸载失败：` + err.Error(), CheckedAt: now, MountedAt: m.MountedAt})
		m.Status, m.Reason = sshfsdata.StatusMounted, `卸载失败：`+err.Error()
		return m, err
	}
	logger.Info(`SSHFS 卸载成功`, zap.Uint(`id`, id), zap.String(`mount_point`, m.MountPoint))
	return s.saveResult(m, sshfs.CheckResult{OK: true}, `已卸载`, now)
}

// saveResult 把检查 / 操作结论落库并回填模型（Status 按真实挂载状态对齐）。
func (s *Service) saveResult(m *sshfsdata.Mount, res sshfs.CheckResult, manual string, now int64) (*sshfsdata.Mount, error) {
	reason := res.FailReason()
	if res.OK {
		reason = manual
		if reason == `` {
			reason = `检查通过`
		}
	}
	mounted, merr := sshfs.IsMounted(m.MountPoint)
	status := sshfsdata.StatusUnmounted
	var mountedAt int64
	if merr == nil && mounted {
		status = sshfsdata.StatusMounted
		mountedAt = m.MountedAt
		if m.MountedAt == 0 {
			mountedAt = now
		}
	}
	if err := s.repo.UpdateStatus(m.Id, sshfsmount.StatusUpdate{Status: status, Reason: reason, CheckedAt: now, MountedAt: mountedAt}); err != nil {
		return nil, err
	}
	m.Status, m.Reason, m.CheckedAt = status, reason, now
	m.MountedAt = mountedAt
	return m, nil
}
