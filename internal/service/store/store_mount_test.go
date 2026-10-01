//go:build unix

// 挂载属主调整测试依赖 syscall.Stat_t（仅 Unix 存在），Windows 下跳过整组用例。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
)

// mountSpecTOML 含挂载 uid 声明的应用描述（uid 0 = 不处理，绝对路径 = 跳过）
const mountSpecTOML = `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"

[[volumes]]
host      = "./logs"
container = "/app/logs"
uid       = 10001

[[volumes]]
host      = "./data"
container = "/app/data"

[[volumes]]
host      = "/var/lib/demo"
container = "/var/lib/demo"
uid       = 1000

[[volumes]]
host      = "../escape"
container = "/escape"
uid       = 1000
`

// TestPlanStoreMounts 挂载目录计划：只处理声明 uid 的相对路径
func TestPlanStoreMounts(t *testing.T) {
	spec, err := ParseStoreApp([]byte(mountSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	workDir := filepath.Join(t.TempDir(), "demo")
	plans, skipped := planStoreMounts(spec, workDir)

	if len(plans) != 1 {
		t.Fatalf("应只有 1 个待处理挂载，实际 %d: %+v", len(plans), plans)
	}
	if plans[0].UID != 10001 || plans[0].Dir != filepath.Join(workDir, "logs") {
		t.Fatalf("挂载计划异常: %+v", plans[0])
	}
	if len(skipped) != 2 {
		t.Fatalf("应跳过绝对路径与越界路径各一条，实际 %+v", skipped)
	}
}

// TestPrepareStoreMountDirs 挂载目录准备：补齐目录、递归调整属主、失败仅告警
func TestPrepareStoreMountDirs(t *testing.T) {
	workDir := t.TempDir()
	logs := filepath.Join(workDir, "logs")
	uid := os.Getuid()

	logsOut, warnings := prepareStoreMountDirs([]StoreMountPlan{{Host: "./logs", Dir: logs, UID: uid}})
	if len(warnings) != 0 {
		t.Fatalf("准备挂载目录不应告警: %v", warnings)
	}
	if len(logsOut) != 1 {
		t.Fatalf("应输出一条处理日志: %v", logsOut)
	}
	nested := filepath.Join(logs, "app.log")
	if err := os.WriteFile(nested, []byte("x"), 0o644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}
	if _, warnings = prepareStoreMountDirs([]StoreMountPlan{{Host: "./logs", Dir: logs, UID: uid}}); len(warnings) != 0 {
		t.Fatalf("二次准备不应告警: %v", warnings)
	}
	if got := fileOwnerUID(t, nested); got != uid {
		t.Fatalf("目录内文件属主应为 %d，实际 %d", uid, got)
	}

	// 失败路径：父级是文件时无法建目录，只应产生告警而不中断
	blocker := filepath.Join(workDir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("写入阻塞文件失败: %v", err)
	}
	_, warnings = prepareStoreMountDirs([]StoreMountPlan{{Host: "./blocker/data", Dir: filepath.Join(blocker, "data"), UID: uid}})
	if len(warnings) != 1 {
		t.Fatalf("不可创建的挂载目录应产生告警: %v", warnings)
	}
}

// TestFormatStoreMountLogs 挂载处理日志汇总
func TestFormatStoreMountLogs(t *testing.T) {
	if got := formatStoreMountLogs(nil, nil); got != `` {
		t.Fatalf("无处理结果应返回空串: %q", got)
	}
	out := formatStoreMountLogs([]string{`挂载目录 ./logs 属主已设为 10001:10001`}, []string{`调整失败`})
	if !containsAll(out, storeMountLogPrefix, storeMountWarningPrefix, `10001:10001`) {
		t.Fatalf("日志汇总不符:\n%s", out)
	}
}

// TestBuildInstallPlanExposesMounts 安装计划应带出挂载目录权限清单
func TestBuildInstallPlanExposesMounts(t *testing.T) {
	spec := mountSpecTOML + "\ncompose = \"services: {}\"\n"
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if len(plan.Mounts) != 1 || plan.Mounts[0].UID != 10001 {
		t.Fatalf("计划未带出挂载权限清单: %+v", plan.Mounts)
	}
	if len(plan.Warnings) == 0 {
		t.Fatalf("绝对路径挂载应产生提示: %+v", plan.Warnings)
	}
}

// fileOwnerUID 读取文件属主 uid
func fileOwnerUID(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("读取文件信息失败: %v", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("当前平台不支持读取属主信息")
	}
	return int(stat.Uid)
}

// containsAll 判断文本是否包含全部片段
func containsAll(text string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
