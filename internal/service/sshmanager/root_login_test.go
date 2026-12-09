package sshmanager

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// writeTestSSHDConfig 在 resolveRoot 内写入 etc/ssh/sshd_config。
func writeTestSSHDConfig(t *testing.T, s *Service, content string) string {
	t.Helper()
	dir := filepath.Join(s.resolveRoot, `etc`, `ssh`)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf(`创建 ssh 配置目录失败: %v`, err)
	}
	path := filepath.Join(dir, `sshd_config`)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf(`写入 sshd_config 失败: %v`, err)
	}
	return path
}

// readTestSSHDConfig 读取 resolveRoot 内的 sshd_config。
func readTestSSHDConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf(`读取 sshd_config 失败: %v`, err)
	}
	return string(data)
}

func TestRootLoginSubsetOfGlobalLogin(t *testing.T) {
	s := newTestService(t)
	path := writeTestSSHDConfig(t, s, "PasswordAuthentication yes\nPermitRootLogin yes\nPubkeyAuthentication yes\n")

	global, err := s.GetGlobalLogin()
	if err != nil {
		t.Fatalf(`读取全局登录方式失败: %v`, err)
	}
	if strings.Compare(string(global.Mode), string(sshdata.LoginModePassword)) != 0 || !global.Password || !global.PublicKey {
		t.Fatalf(`默认全局登录方式不符合预期: %+v`, global)
	}
	if global.Explicit != true {
		t.Fatalf(`PasswordAuthentication 显式配置时 explicit 应为 true`)
	}

	root, err := s.GetRootLogin()
	if err != nil {
		t.Fatalf(`读取 root 登录权限失败: %v`, err)
	}
	if strings.Compare(string(root.GlobalMode), string(sshdata.LoginModePassword)) != 0 || root.Inconsistent {
		t.Fatalf(`允许密码模式下 root 不应冲突: %+v`, root)
	}
	if len(root.Options) != 3 {
		t.Fatalf(`允许密码模式下应有 3 个 root 档位，得到 %d`, len(root.Options))
	}
	for _, opt := range root.Options {
		if opt.Disabled {
			t.Fatalf(`允许密码模式下档位 %s 不应被禁用`, opt.Value)
		}
	}

	backup, adjusted, rootValue, err := s.SetGlobalLogin(sshdata.LoginModeKeyOnly)
	if err != nil {
		t.Fatalf(`切换为仅密钥登录失败: %v`, err)
	}
	if !adjusted || strings.Compare(string(rootValue), string(sshdata.RootLoginProhibitPassword)) != 0 {
		t.Fatalf(`switch key-only 应把 root=yes 同步降为 prohibit-password，got adjusted=%v value=%s`, adjusted, rootValue)
	}
	if !strings.HasSuffix(backup, `.gopanel.bak`) {
		t.Fatalf(`备份路径应以 .gopanel.bak 结尾，得到 %s`, backup)
	}
	body := readTestSSHDConfig(t, path)
	if !strings.Contains(body, "PasswordAuthentication no") {
		t.Fatalf(`写入后应包含 PasswordAuthentication no:\n%s`, body)
	}
	if !strings.Contains(body, "PermitRootLogin prohibit-password") {
		t.Fatalf(`写入后应包含 PermitRootLogin prohibit-password:\n%s`, body)
	}

	root, err = s.GetRootLogin()
	if err != nil {
		t.Fatalf(`重新读取 root 登录权限失败: %v`, err)
	}
	if strings.Compare(string(root.GlobalMode), string(sshdata.LoginModeKeyOnly)) != 0 || strings.Compare(string(root.Value), string(sshdata.RootLoginProhibitPassword)) != 0 {
		t.Fatalf(`仅密钥模式下 root 应为 prohibit-password，got %+v`, root)
	}
	if root.Inconsistent {
		t.Fatalf(`同步调整后 root 不应再与全局冲突`)
	}
	if opt := findRootOption(root.Options, string(sshdata.RootLoginYes)); opt == nil || !opt.Disabled {
		t.Fatalf(`仅密钥模式下「允许密码登录」应被禁用，options=%+v`, root.Options)
	}

	if _, err := s.SetRootLogin(sshdata.RootLoginYes); !errors.Is(err, ErrRootLoginNotAllowed) {
		t.Fatalf(`仅密钥模式下设置 root=yes 应返回 ErrRootLoginNotAllowed，得到 %v`, err)
	}

	// 恢复全局允许密码后，root 可再选择允许密码登录。
	if _, _, _, err := s.SetGlobalLogin(sshdata.LoginModePassword); err != nil {
		t.Fatalf(`恢复允许密码登录失败: %v`, err)
	}
	if _, err := s.SetRootLogin(sshdata.RootLoginYes); err != nil {
		t.Fatalf(`允许密码模式下设置 root=yes 应成功，得到 %v`, err)
	}
	body = readTestSSHDConfig(t, path)
	if !strings.Contains(body, "PasswordAuthentication yes") || !strings.Contains(body, "PermitRootLogin yes") {
		t.Fatalf(`恢复后配置不符合预期:\n%s`, body)
	}
}

func TestRootLoginReportsInconsistentLegacyConfig(t *testing.T) {
	s := newTestService(t)
	writeTestSSHDConfig(t, s, "PasswordAuthentication no\nPermitRootLogin yes\n")

	global, err := s.GetGlobalLogin()
	if err != nil {
		t.Fatalf(`读取全局登录方式失败: %v`, err)
	}
	if strings.Compare(string(global.Mode), string(sshdata.LoginModeKeyOnly)) != 0 || !global.Inconsistent {
		t.Fatalf(`存量 key-only + root=yes 应报告冲突: %+v`, global)
	}

	root, err := s.GetRootLogin()
	if err != nil {
		t.Fatalf(`读取 root 登录权限失败: %v`, err)
	}
	if !root.Inconsistent || strings.Compare(string(root.Value), string(sshdata.RootLoginYes)) != 0 {
		t.Fatalf(`存量冲突配置应保留原值并标记 inconsistent: %+v`, root)
	}
	if opt := findRootOption(root.Options, string(sshdata.RootLoginYes)); opt == nil || !opt.Disabled {
		t.Fatalf(`冲突时 root=yes 选项应禁用: %+v`, root.Options)
	}

	if _, err := s.SetRootLogin(sshdata.RootLoginNo); err != nil {
		t.Fatalf(`冲突配置下设置 root=no 应成功: %v`, err)
	}
	root, err = s.GetRootLogin()
	if err != nil {
		t.Fatalf(`重新读取 root 登录权限失败: %v`, err)
	}
	if root.Inconsistent {
		t.Fatalf(`改为 root=no 后不应再冲突`)
	}
}

func TestGlobalLoginDefaultsToPasswordWhenUnset(t *testing.T) {
	s := newTestService(t)
	writeTestSSHDConfig(t, s, "PermitRootLogin prohibit-password\n")

	global, err := s.GetGlobalLogin()
	if err != nil {
		t.Fatalf(`读取全局登录方式失败: %v`, err)
	}
	if strings.Compare(string(global.Mode), string(sshdata.LoginModePassword)) != 0 || global.Explicit {
		t.Fatalf(`未显式配置 PasswordAuthentication 时应默认允许密码且 explicit=false: %+v`, global)
	}
	if !global.Password {
		t.Fatalf(`默认应允许密码认证`)
	}
}

func findRootOption(options []sshdata.RootLoginOption, value string) *sshdata.RootLoginOption {
	for i := range options {
		if strings.Compare(options[i].Value, value) == 0 {
			return &options[i]
		}
	}
	return nil
}
