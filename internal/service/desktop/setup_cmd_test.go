// setup_cmd_test.go 快捷配置的脚本执行口径：面板代执行 = 落盘内嵌适配脚本 +
// bash 显式执行，参数必须跳过交互确认与面板自管的步骤（systemd 服务 / guacd 校验）。
//
// 回归背景：安装命令曾由 Go 侧手拼 apt argv，包清单以空格整串作为单个 argv
// 元素传给 exec，apt 把 "xorg lightdm xfce4 ..." 当成一个包名，报
// 「Unable to locate package ...」。现安装收口到多发行版适配脚本（脚本内逐包
// 成参），Go 侧只剩「bash <落盘脚本> + 固定参数」，本文件固化这一契约。
package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/scripts"
)

// TestDesktopSetupScriptArgv 执行 argv 契约：bash 显式执行 + 落盘路径 + 全部
// 代执行参数；不经 shell 分词，前两个参数不得含空格。
func TestDesktopSetupScriptArgv(t *testing.T) {
	scriptPath := filepath.Join(`/tmp`, `x`, scripts.FileX11)
	argv := desktopSetupScriptArgv(scriptPath)
	if len(argv) != 2+len(setupScriptFlags) {
		t.Fatalf("argv 应为 bash + 脚本路径 + %d 个参数，实际: %v", len(setupScriptFlags), argv)
	}
	if strings.Compare(argv[0], `bash`) != 0 {
		t.Fatalf("应显式以 bash 执行（脚本用到数组等 bash 特性）: %v", argv)
	}
	if strings.Compare(argv[1], scriptPath) != 0 {
		t.Fatalf("argv[1] 应为落盘路径 %q，实际 %q", scriptPath, argv[1])
	}
	for i, flag := range setupScriptFlags {
		if got := argv[2+i]; strings.Compare(got, flag) != 0 {
			t.Errorf("argv[%d] = %q，期望 %q", 2+i, got, flag)
		}
	}
	// exec 不经 shell 分词：bash 与脚本路径含空格会被当成多个参数
	for _, arg := range argv[:2] {
		if strings.Contains(arg, ` `) {
			t.Errorf("参数 %q 含空格：会被 exec 拆散", arg)
		}
	}
}

// TestDesktopSetupScriptDisplayMatchesArgv 展示口径（plan 组件命令 / 任务日志）
// 与实际执行参数一致：必须包含 bash、脚本名与全部代执行参数，并说明多发行版。
func TestDesktopSetupScriptDisplayMatchesArgv(t *testing.T) {
	for _, part := range append([]string{`bash`, scripts.FileX11}, setupScriptFlags...) {
		if !strings.Contains(desktopSetupScriptDisplay, part) {
			t.Errorf("Display 缺少 %q: %q", part, desktopSetupScriptDisplay)
		}
	}
	if !strings.Contains(desktopSetupScriptDisplay, `多发行版`) {
		t.Errorf("Display 应说明多发行版自适应: %q", desktopSetupScriptDisplay)
	}
}

// TestMaterializeSetupScript 落盘产物：文件名与内嵌脚本一致、内容逐字节相同、
// 权限 0700（脚本含安装动作，不对其它用户开放）。
func TestMaterializeSetupScript(t *testing.T) {
	path, cleanup, err := materializeSetupScript()
	if err != nil {
		t.Fatalf("落盘失败: %v", err)
	}
	t.Cleanup(cleanup)
	if strings.Compare(filepath.Base(path), scripts.FileX11) != 0 {
		t.Fatalf("落盘文件名应保持原名 %s，实际 %s", scripts.FileX11, filepath.Base(path))
	}
	_, want, err := scripts.SetupScript(setupScriptKind)
	if err != nil {
		t.Fatalf("取出内嵌脚本失败: %v", err)
	}
	if !strings.HasPrefix(want, `#!/usr/bin/env bash`) {
		t.Fatal("内嵌脚本应为 bash 脚本")
	}
	got, err := os.ReadFile(path) // #nosec G304 -- 路径来自刚落盘的临时目录
	if err != nil {
		t.Fatalf("读取落盘脚本失败: %v", err)
	}
	if strings.Compare(string(got), want) != 0 {
		t.Fatal("落盘内容应与内嵌脚本逐字节一致")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("脚本权限应为 0700，实际 %v", info.Mode().Perm())
	}
}

// TestMaterializeSetupScriptCleanup 清理函数应整目录删除（不留临时残骸）。
func TestMaterializeSetupScriptCleanup(t *testing.T) {
	path, cleanup, err := materializeSetupScript()
	if err != nil {
		t.Fatalf("落盘失败: %v", err)
	}
	dir := filepath.Dir(path)
	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("cleanup 应删除临时目录 %s", dir)
	}
}
