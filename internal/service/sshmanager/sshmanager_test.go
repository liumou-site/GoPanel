package sshmanager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 多候选单元并存时按实际运行进程/自启状态选服务名
func TestSelectServiceUnit(t *testing.T) {
	cands := []string{`ssh`, `sshd`}

	// 用户场景：ssh 单元存在但实际由 sshd 运行 → 应选 sshd
	got := selectServiceUnit(cands,
		func(unit string) (string, bool) {
			if strings.Compare(unit, `sshd`) == 0 {
				return `1234`, true
			}
			return `0`, true
		},
		func(unit string) bool { return strings.Compare(unit, `ssh`) == 0 })
	if strings.Compare(got, `sshd`) != 0 {
		t.Fatalf("实际运行 sshd 时应选中 sshd，得到 %q", got)
	}

	// 反向场景：sshd 单元存在但实际由 ssh 运行 → 应选 ssh
	got = selectServiceUnit(cands,
		func(unit string) (string, bool) {
			if strings.Compare(unit, `ssh`) == 0 {
				return `5678`, true
			}
			return `0`, true
		},
		func(unit string) bool { return false })
	if strings.Compare(got, `ssh`) != 0 {
		t.Fatalf("实际运行 ssh 时应选中 ssh，得到 %q", got)
	}

	// 均未运行：优先开机自启的单元
	got = selectServiceUnit(cands,
		func(unit string) (string, bool) { return `0`, true },
		func(unit string) bool { return strings.Compare(unit, `sshd`) == 0 })
	if strings.Compare(got, `sshd`) != 0 {
		t.Fatalf("均未运行时应选中自启的 sshd，得到 %q", got)
	}

	// 均未运行且均未自启：兜底首个候选
	got = selectServiceUnit(cands,
		func(unit string) (string, bool) { return `0`, true },
		func(unit string) bool { return false })
	if strings.Compare(got, `ssh`) != 0 {
		t.Fatalf("兜底应选中首个候选 ssh，得到 %q", got)
	}
}

// serviceCandidates 从 systemd 单元目录识别实际存在的 SSH 单元
func TestServiceCandidates(t *testing.T) {
	dir := t.TempDir()
	old := systemdUnitDirs
	systemdUnitDirs = []string{dir}
	defer func() { systemdUnitDirs = old }()

	if err := os.WriteFile(filepath.Join(dir, `ssh.service`), []byte(`[Unit]`), 0o644); err != nil {
		t.Fatalf("写单元文件失败: %v", err)
	}
	s := &Service{}
	if got := s.serviceCandidates(); len(got) != 1 || strings.Compare(got[0], `ssh`) != 0 {
		t.Fatalf("仅 ssh.service 时应得到 [ssh]，得到 %v", got)
	}

	if err := os.WriteFile(filepath.Join(dir, `sshd.service`), []byte(`[Unit]`), 0o644); err != nil {
		t.Fatalf("写单元文件失败: %v", err)
	}
	if got := s.serviceCandidates(); len(got) != 2 || strings.Compare(got[0], `ssh`) != 0 || strings.Compare(got[1], `sshd`) != 0 {
		t.Fatalf("两单元并存时应得到 [ssh sshd]，得到 %v", got)
	}
}

// sshd_config 解析：行解析、注释剥离、引号、多值指令与 Include 展开。

func TestParseLine(t *testing.T) {
	kw, val, ok := parseLine("PermitRootLogin yes")
	if !ok || strings.Compare(kw, "PermitRootLogin") != 0 || strings.Compare(val, "yes") != 0 {
		t.Fatalf("解析失败: %q %q %v", kw, val, ok)
	}
	_, _, ok = parseLine("# comment")
	if ok {
		t.Fatal("注释行不应解析")
	}
	_, _, ok = parseLine("")
	if ok {
		t.Fatal("空行不应解析")
	}
}

func TestStripCommentAndUnquote(t *testing.T) {
	if got := stripComment(`Port 2222 # comment`); strings.Compare(got, "Port 2222") != 0 {
		t.Fatalf("stripComment = %q", got)
	}
	if got := unquote(`"quoted value"`); strings.Compare(got, "quoted value") != 0 {
		t.Fatalf("unquote = %q", got)
	}
	if got := unquote(`plain`); strings.Compare(got, "plain") != 0 {
		t.Fatalf("unquote(plain) = %q", got)
	}
}

func TestSplitFields(t *testing.T) {
	// strings.Fields 按空白拆分（引号不做特殊处理）
	fields := splitFields(`AllowUsers root  "dev user"`)
	if len(fields) != 4 || strings.Compare(fields[0], "AllowUsers") != 0 || strings.Compare(fields[1], "root") != 0 {
		t.Fatalf("splitFields = %v", fields)
	}
}

func TestSSHDConfigParseAndGet(t *testing.T) {
	// 测试数据不依赖仓库 testdata（该目录被 .gitignore 排除），
	// 改为临时目录内联构造，保证克隆后任意环境可跑。
	content := "# 测试配置\nPort 2222\nPermitRootLogin yes\nAllowUsers root dev\n" +
		"Include /etc/ssh/sshd_config.d/*.conf\n"
	path := filepath.Join(t.TempDir(), "sshd_config_test.conf")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}
	cfg, err := loadSSHDConfig(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if cfg == nil {
		t.Fatal("配置不应为空")
	}
	port := cfg.get("Port")
	if strings.Compare(port, "") == 0 {
		t.Fatal("应解析到 Port")
	}
	if got := cfg.firstPort(); strings.Compare(got, "") == 0 {
		t.Fatal("firstPort 不应为空")
	}
	users := cfg.userNames("AllowUsers")
	if len(users) == 0 {
		t.Fatal("AllowUsers 应解析出用户")
	}
	if dirs := cfg.findAll("Include"); len(dirs) == 0 {
		t.Fatal("Include 应解析出目录")
	}
}
