// validate_test.go 守护自定义配置校验的单元测试：服务名归一化与存在性判定、
// 源目录形态判定、sshd -t 复核、源目录端口解析。
// 校验依赖的绝对路径与外部命令均走注入点，测试在临时目录内离线完成。
package sshguard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withValidateRoot 把校验涉及的绝对路径重定向到临时目录，并注入外部命令。
// runOK 控制 sshd -t 的成败；systemctl 一律视为「单元不存在」，避免掩盖
// 单元文件判定逻辑。
func withValidateRoot(t *testing.T, runOK bool) string {
	t.Helper()
	root := t.TempDir()
	prevRoot, prevRun, prevLookup := validateRoot, runCommand, lookupCommand
	validateRoot = root
	lookupCommand = func(string) string { return `systemctl` }
	runCommand = func(name string, args ...string) (string, error) {
		if strings.HasSuffix(name, `systemctl`) {
			return ``, errors.New(`Unit not found`)
		}
		if runOK {
			return `ok`, nil
		}
		return `bad config`, errors.New(`exit status 1`)
	}
	t.Cleanup(func() {
		validateRoot, runCommand, lookupCommand = prevRoot, prevRun, prevLookup
	})
	return root
}

// writeFile 在（重定向后的）绝对路径写入内容，父目录自动创建。
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(vPath(path)), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(vPath(path), []byte(content), 0o600); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

// TestNormalizeServiceName 服务名归一化：去空白与 .service 后缀。
func TestNormalizeServiceName(t *testing.T) {
	cases := map[string]string{
		`  sshd  `:      `sshd`,
		`sshd.service`:  `sshd`,
		` ssh.service `: `ssh`,
		`custom-ssh@x`:  `custom-ssh@x`,
	}
	for in, want := range cases {
		if got := NormalizeServiceName(in); strings.Compare(got, want) != 0 {
			t.Fatalf("NormalizeServiceName(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestValidateService 服务名校验：空值放行，格式非法 / 单元不存在拒绝，
// 单元文件存在（含带 .service 的写法）通过。
func TestValidateService(t *testing.T) {
	withValidateRoot(t, true)
	if err := ValidateService(``); err != nil {
		t.Fatalf("空值应表示自动探测，直接通过，实际: %v", err)
	}
	if err := ValidateService(`ssh d`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("含空格的服务名应被拒绝，实际: %v", err)
	}
	if err := ValidateService(`a/b`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("含路径分隔符的服务名应被拒绝，实际: %v", err)
	}
	if err := ValidateService(`my-ssh`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("单元不存在的服务应被拒绝，实际: %v", err)
	}
	writeFile(t, `/etc/systemd/system/my-ssh.service`, `[Unit]`)
	if err := ValidateService(`my-ssh.service`); err != nil {
		t.Fatalf("单元文件存在时应通过，实际: %v", err)
	}
}

// TestValidateSourceDir 源目录校验：形态判定与 sshd -t 复核。
func TestValidateSourceDir(t *testing.T) {
	withValidateRoot(t, true)

	if err := ValidateSourceDir(``); err != nil {
		t.Fatalf("空值应表示自动探测，直接通过，实际: %v", err)
	}
	if err := ValidateSourceDir(`relative/ssh`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("相对路径应被拒绝，实际: %v", err)
	}
	if err := ValidateSourceDir(`/opt/missing-ssh`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("不存在的目录应被拒绝，实际: %v", err)
	}
	writeFile(t, `/opt/plain-file`, `x`)
	if err := ValidateSourceDir(`/opt/plain-file`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("文件路径应被拒绝，实际: %v", err)
	}
	// 普通配置目录：会被守护库固定备份源为 /etc/ssh，必须拒绝
	writeFile(t, `/opt/ssh/sshd_config`, `Port 22`)
	if err := ValidateSourceDir(`/opt/ssh`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("非 /etc/ssh 的配置目录应被拒绝，实际: %v", err)
	}
	// 非配置目录且非安装前缀：拒绝
	writeFile(t, `/opt/empty/keep`, `x`)
	if err := ValidateSourceDir(`/opt/empty`); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("无 sshd_config 的目录应被拒绝，实际: %v", err)
	}
}

// TestValidateSourceDirAccepted 通过路径：/etc/ssh（含 sshd 二进制探测）与
// 编译安装前缀形态。
func TestValidateSourceDirAccepted(t *testing.T) {
	withValidateRoot(t, true)
	writeFile(t, `/usr/sbin/sshd`, `bin`)
	writeFile(t, `/etc/ssh/sshd_config`, `Port 22`)
	if err := ValidateSourceDir(`/etc/ssh`); err != nil {
		t.Fatalf("/etc/ssh 应通过校验，实际: %v", err)
	}
	writeFile(t, `/usr/local/openssh/bin/ssh`, `bin`)
	writeFile(t, `/usr/local/openssh/sbin/sshd`, `bin`)
	writeFile(t, `/usr/local/openssh/etc/ssh_config`, ``)
	writeFile(t, `/usr/local/openssh/etc/sshd_config`, `Port 2222`)
	if err := ValidateSourceDir(`/usr/local/openssh`); err != nil {
		t.Fatalf("编译安装前缀应通过校验，实际: %v", err)
	}
}

// TestValidateSourceDirTestFailure sshd -t 失败时严格拒绝（不放行无法证明可用的配置）。
func TestValidateSourceDirTestFailure(t *testing.T) {
	withValidateRoot(t, false)
	writeFile(t, `/usr/sbin/sshd`, `bin`)
	writeFile(t, `/etc/ssh/sshd_config`, `Port 22`)
	if err := ValidateSourceDir(`/etc/ssh`); err == nil {
		t.Fatal("sshd -t 失败时应拒绝自定义源目录")
	} else if !strings.Contains(err.Error(), `sshd -t`) {
		t.Fatalf("错误信息应说明 sshd -t 校验失败，实际: %v", err)
	}
}

// TestPortFromSourceDir 源目录端口解析：兼容配置目录与编译安装前缀两种形态。
func TestPortFromSourceDir(t *testing.T) {
	withValidateRoot(t, true)
	if got := portFromSourceDir(`/etc/ssh`); got != 0 {
		t.Fatalf("无配置文件时应返回 0，实际 %d", got)
	}
	writeFile(t, `/opt/ssh/sshd_config`, "# Port 2200\nPort 2222\n")
	if got := portFromSourceDir(`/opt/ssh`); got != 2222 {
		t.Fatalf("应解析出 2222，实际 %d", got)
	}
	writeFile(t, `/usr/local/openssh/etc/sshd_config`, `Port 22022`)
	writeFile(t, `/usr/local/openssh/bin/ssh`, `bin`)
	if got := portFromSourceDir(`/usr/local/openssh`); got != 22022 {
		t.Fatalf("编译安装前缀应解析出 22022，实际 %d", got)
	}
}

// TestCustomConfigRoundTrip 自定义配置持久化：写入 / 读取 / 空值清除。
func TestCustomConfigRoundTrip(t *testing.T) {
	newTestEnv(t)
	if c := getCustom(); strings.Compare(c.Service, ``) != 0 || strings.Compare(c.SourceDir, ``) != 0 {
		t.Fatalf("初始应为空配置，实际: %+v", c)
	}
	if err := saveCustom(&CustomConfig{Service: `sshd.service`, SourceDir: `/usr/local/openssh/`}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	c := getCustom()
	if strings.Compare(c.Service, `sshd`) != 0 || strings.Compare(c.SourceDir, `/usr/local/openssh`) != 0 {
		t.Fatalf("读取结果未归一化: %+v", c)
	}
	if err := saveCustom(&CustomConfig{}); err != nil {
		t.Fatalf("清除失败: %v", err)
	}
	if c := getCustom(); strings.Compare(c.Service, ``) != 0 || strings.Compare(c.SourceDir, ``) != 0 {
		t.Fatalf("清除后应为空配置，实际: %+v", c)
	}
}
