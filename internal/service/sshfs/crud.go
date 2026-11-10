// crud.go SSHFS 挂载配置的 CRUD 与校验（从 service.go 拆出，单文件 ≤ 300 行门禁）。
package sshfs

import (
	"fmt"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/util"

	sshfs "cnb.cool/liuyi178/sshfs-go/sdk"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"go.uber.org/zap"
)

// encryptPassword 加密 SSH 密码（空值原样返回）
func encryptPassword(plain string) (string, error) {
	return secret.Encrypt(plain, secret.ContextSSHFSMountCredential)
}

// validateRequest 配置保存前的基础校验（与 SDK Check 的参数口径一致，
// 提前到保存时刻反馈；另加同挂载点冲突检查）。
// 编辑场景（excludeID 非空）密码留空表示保留原密码：用旧配置解密后的
// 密码参与认证参数校验，不拦截提交（与上游 sshfs-go 同语义）。
func (s *Service) validateRequest(req *sshfsdata.UpsertRequest, excludeID uint) error {
	target := sshfs.Target{
		Host: req.Host, Port: req.Port, RemoteDir: req.RemoteDir, MountPoint: req.MountPoint,
	}
	if err := sshfs.ValidateTarget(target); err != nil {
		return err
	}
	password := req.Password
	if sshfs.AuthMode(req.AuthMode) == sshfs.AuthPassword &&
		strings.TrimSpace(password) == `` && excludeID != 0 {
		// 编辑时密码留空：取旧配置托管密文解密后校验（保留语义）
		if old, gerr := s.repo.Get(excludeID); gerr == nil && old != nil {
			if plain, derr := decryptPassword(old.Password); derr == nil {
				password = plain
			}
		}
	}
	auth := sshfs.Auth{Mode: sshfs.AuthMode(req.AuthMode), KeyPath: req.KeyPath, Password: password}
	if err := sshfs.ValidateAuth(auth); err != nil {
		return err
	}
	list, err := s.repo.List()
	if err != nil {
		return err
	}
	for _, m := range list {
		if m.Id == excludeID {
			continue
		}
		if filepath.Clean(m.MountPoint) == filepath.Clean(req.MountPoint) {
			return fmt.Errorf(`%w: 挂载点 %s 已被配置 %q 占用，一个挂载点只能服务一条配置`,
				berrors.ErrInvalidInput, req.MountPoint, m.Name)
		}
	}
	return nil
}

// applyRequest 把请求字段拷贝进模型（Create / Update 共用），密码加密落库。
func (s *Service) applyRequest(m *sshfsdata.Mount, req *sshfsdata.UpsertRequest) error {
	m.Name = strings.TrimSpace(req.Name)
	m.Host = strings.TrimSpace(req.Host)
	m.Port = req.Port
	m.User = strings.TrimSpace(req.User)
	m.AuthMode = string(sshfs.AuthMode(req.AuthMode))
	m.KeyPath = strings.TrimSpace(req.KeyPath)
	// 密码留空且为编辑场景时保留旧密文（前端不回传明文）
	if req.Password != `` {
		cipherText, err := encryptPassword(req.Password)
		if err != nil {
			return fmt.Errorf(`加密挂载密码失败: %w`, err)
		}
		m.Password = cipherText
	} else if m.AuthMode != string(sshfs.AuthPassword) {
		m.Password = ``
	}
	m.RemoteDir = strings.TrimSpace(req.RemoteDir)
	m.MountPoint = strings.TrimSpace(req.MountPoint)
	m.Options = strings.Join(req.Options, ` `)
	m.AutoMount = req.AutoMount
	m.Enabled = req.Enabled
	return nil
}

// Create 新增配置（校验通过后落库；名称留空时用「远程源 → 挂载点」兜底）。
func (s *Service) Create(req *sshfsdata.UpsertRequest) (*sshfsdata.Mount, error) {
	if err := s.validateRequest(req, 0); err != nil {
		return nil, err
	}
	m := &sshfsdata.Mount{
		Status:  sshfsdata.StatusUnmounted,
		Created: util.ToUint(nowSec()),
		Updated: util.ToUint(nowSec()),
	}
	if err := s.applyRequest(m, req); err != nil {
		return nil, err
	}
	if m.Name == `` {
		m.Name = defaultName(m)
	}
	if err := s.repo.Create(m); err != nil {
		return nil, err
	}
	logger.Info(`新增 SSHFS 挂载配置`,
		zap.String(`name`, m.Name), zap.String(`host`, m.Host), zap.String(`mount_point`, m.MountPoint))
	return m, nil
}

// Update 更新配置（不改运行状态；密码留空保留旧密文）。
func (s *Service) Update(id uint, req *sshfsdata.UpsertRequest) (*sshfsdata.Mount, error) {
	m, err := s.repo.Get(id)
	if err != nil {
		return nil, err
	}
	if err := s.validateRequest(req, id); err != nil {
		return nil, err
	}
	if err := s.applyRequest(m, req); err != nil {
		return nil, err
	}
	if m.Name == `` {
		m.Name = defaultName(m)
	}
	if err := s.repo.Update(m); err != nil {
		return nil, err
	}
	logger.Info(`更新 SSHFS 挂载配置`, zap.Uint(`id`, id), zap.String(`name`, m.Name))
	return m, nil
}

// Delete 删除配置。已挂载时拒绝（先卸载再删除，避免配置删了挂载还在的失控状态）。
func (s *Service) Delete(id uint) error {
	m, err := s.repo.Get(id)
	if err != nil {
		return err
	}
	if mounted, merr := sshfs.IsMounted(m.MountPoint); merr == nil && mounted {
		return fmt.Errorf(`%w: 挂载点 %s 当前处于挂载状态，请先卸载再删除配置`,
			berrors.ErrInvalidInput, m.MountPoint)
	}
	logger.Info(`删除 SSHFS 挂载配置`, zap.Uint(`id`, id), zap.String(`name`, m.Name))
	return s.repo.Delete(id)
}

// defaultName 名称兜底：user@host:dir
func defaultName(m *sshfsdata.Mount) string {
	sess := m.Host
	if m.User != `` {
		sess = m.User + `@` + m.Host
	}
	return sess + `:` + m.RemoteDir
}

// splitOptions 空格分隔的 sshfs -o 参数拆分
func splitOptions(text string) []string {
	fields := strings.Fields(text)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != `` {
			out = append(out, f)
		}
	}
	return out
}
