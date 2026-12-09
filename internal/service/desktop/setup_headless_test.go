// setup_headless_test.go 无头环境补救的纯逻辑：dummy 安装命令映射与虚拟显示
// 配置文件的落盘内容 / 权限 / 幂等。
package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDummyInstallArgv 各包管理器的安装命令逐参形态（exec 不经 shell 分词，
// 参数不得含空格）；未知包管理器返回 nil 由调用方报错。
func TestDummyInstallArgv(t *testing.T) {
	cases := map[string][]string{
		`apt-get`: {`env`, `DEBIAN_FRONTEND=noninteractive`, `apt-get`, `install`, `-y`, `xserver-xorg-video-dummy`},
		`dnf`:     {`dnf`, `install`, `-y`, `xorg-x11-drv-dummy`},
		`yum`:     {`yum`, `install`, `-y`, `xorg-x11-drv-dummy`},
		`zypper`:  {`zypper`, `--non-interactive`, `install`, `-y`, `xf86-video-dummy`},
		`pacman`:  {`pacman`, `-S`, `--noconfirm`, `--needed`, `xf86-video-dummy`},
	}
	for pm, want := range cases {
		got := dummyInstallArgv(pm)
		if len(got) != len(want) {
			t.Errorf("%s 命令参数数不符: %v", pm, got)
			continue
		}
		for i := range want {
			if strings.Compare(got[i], want[i]) != 0 {
				t.Errorf("%s argv[%d] = %q，期望 %q", pm, i, got[i], want[i])
			}
		}
		// exec 逐参传递：除 DEBIAN_FRONTEND=noninteractive 这类 KEY=VALUE 形态外
		// 不得含空格，否则会被当成单个参数
		for _, arg := range got {
			if strings.Contains(arg, ` `) && !strings.Contains(arg, `=`) {
				t.Errorf("%s 参数 %q 含空格", pm, arg)
			}
		}
	}
	if got := dummyInstallArgv(`emerge`); got != nil {
		t.Errorf("未知包管理器应返回 nil: %v", got)
	}
}

// TestWriteDummyXorgConf 虚拟显示配置：内容含 dummy 驱动与目标分辨率、
// 目录 0750 / 文件 0600、重复写入幂等。
func TestWriteDummyXorgConf(t *testing.T) {
	path := filepath.Join(t.TempDir(), `xorg.conf.d`, `10-gopanel-dummy.conf`)
	if err := writeDummyXorgConf(path, `1920x1080`); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	data, err := os.ReadFile(path) // #nosec G304 -- 测试读刚落盘的临时文件
	if err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	text := string(data)
	for _, want := range []string{`Driver     "dummy"`, `Modes  "1920x1080"`, `Section "Screen"`, `由 GoPanel 写入`} {
		if !strings.Contains(text, want) {
			t.Errorf("配置缺少 %q: %s", want, text)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("conf 权限应为 0600，实际 %v", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat 目录失败: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o750 {
		t.Fatalf("目录权限应为 0750，实际 %v", dirInfo.Mode().Perm())
	}
	// 幂等：重复写入同内容不报错
	if err = writeDummyXorgConf(path, `1920x1080`); err != nil {
		t.Fatalf("重复写入失败: %v", err)
	}
}

// TestDummyXorgConfDoc 头部说明：写明恢复方法（删文件 + 重启 lightdm）。
func TestDummyXorgConfDoc(t *testing.T) {
	conf := dummyXorgConf(`1920x1080`)
	if !strings.Contains(conf, `删除本文件并重启 lightdm`) {
		t.Errorf("配置头应说明恢复方法: %s", conf)
	}
}

// TestGreeterInstallArgv greeter 补装命令映射（包名跨发行版一致）。
func TestGreeterInstallArgv(t *testing.T) {
	for _, pm := range []string{`apt-get`, `dnf`, `yum`, `zypper`, `pacman`} {
		argv := greeterInstallArgv(pm)
		if len(argv) == 0 {
			t.Fatalf("%s 的 greeter 安装命令为空", pm)
		}
		found := false
		for _, arg := range argv {
			if strings.Compare(arg, `lightdm-gtk-greeter`) == 0 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s 命令应包含 lightdm-gtk-greeter: %v", pm, argv)
		}
	}
	if got := greeterInstallArgv(`emerge`); got != nil {
		t.Errorf("未知包管理器应返回 nil: %v", got)
	}
}

// TestDisplayLogTail 诊断采集：存在的日志文件取尾部并带路径标注，不存在
// 的文件静默跳过。
func TestDisplayLogTail(t *testing.T) {
	dir := t.TempDir()
	orig := displayLogCandidates
	t.Cleanup(func() { displayLogCandidates = orig })
	p1 := filepath.Join(dir, `lightdm.log`)
	content := ""
	for i := 1; i <= 20; i++ {
		content += fmt.Sprintf("line-%d\n", i)
	}
	if err := os.WriteFile(p1, []byte(content), 0o600); err != nil {
		t.Fatalf("写日志失败: %v", err)
	}
	displayLogCandidates = []string{p1, filepath.Join(dir, `not-exist.log`)}

	out := displayLogTail()
	if !strings.Contains(out, `lightdm.log`) || !strings.Contains(out, `line-20`) {
		t.Fatalf("应包含文件名与日志尾部: %s", out)
	}
	if strings.Contains(out, `line-8\n`) || strings.Contains(out, `line-7`) {
		t.Fatalf("应只保留尾部 12 行: %s", out)
	}
	if strings.Contains(out, `not-exist`) {
		t.Fatalf("不存在的文件不应出现在输出: %s", out)
	}

	// 全部缺失时的兜底文案
	displayLogCandidates = []string{filepath.Join(dir, `nope`)}
	if got := displayLogTail(); !strings.Contains(got, `未找到`) {
		t.Fatalf("无日志时应给出说明: %s", got)
	}
}
