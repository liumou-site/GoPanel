//go:build unix

// 挂载属主调整测试依赖 syscall.Stat_t（仅 Unix 存在），Windows 下跳过整组用例。
package service

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// mountSpecTOML 含挂载属主 / 属组声明的应用描述：数字 ID、英文名称、未声明、
// 绝对路径、越界路径、本机不存在的名称各一条
const mountSpecTOML = `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"

[[volumes]]
host      = "./logs"
container = "/app/logs"
uid       = 10001
gid       = 10001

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

[[volumes]]
host      = "./missing"
container = "/app/missing"
uid       = "no_such_user_9x9"

[[volumes]]
host      = "./named"
container = "/app/named"
uid       = "root"
gid       = "root"
`

// TestPlanStoreMounts 挂载目录计划：只处理声明属主 / 属组的挂载，
// 数字 ID 与英文名称都能解析；绝对路径纳入处理，越界路径 / 不存在的名称跳过
func TestPlanStoreMounts(t *testing.T) {
	spec, err := ParseStoreApp([]byte(mountSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	workDir := filepath.Join(t.TempDir(), "demo")
	plans, skipped := planStoreMounts(spec.Volumes, workDir)

	if len(plans) != 3 {
		t.Fatalf("应有 3 个待处理挂载（数字 + 绝对路径 + 名称），实际 %d: %+v", len(plans), plans)
	}
	if strings.Compare(plans[0].UID, `10001`) != 0 || strings.Compare(plans[0].GID, `10001`) != 0 || strings.Compare(plans[0].Dir, filepath.Join(workDir, "logs")) != 0 {
		t.Fatalf("数字 ID 挂载计划异常: %+v", plans[0])
	}
	if plans[0].uid != 10001 || plans[0].gid != 10001 {
		t.Fatalf("数字 ID 应解析为 10001:10001，实际 %d:%d", plans[0].uid, plans[0].gid)
	}
	if strings.Compare(plans[1].UID, `1000`) != 0 || strings.Compare(plans[1].Dir, `/var/lib/demo`) != 0 || !plans[1].abs {
		t.Fatalf("绝对路径挂载应纳入计划: %+v", plans[1])
	}
	if strings.Compare(plans[2].UID, `root`) != 0 || plans[2].uid != 0 || plans[2].gid != 0 {
		t.Fatalf("英文名称挂载计划异常: %+v", plans[2])
	}
	if len(skipped) != 2 {
		t.Fatalf("应跳过越界路径 / 不存在名称各一条，实际 %d: %+v", len(skipped), skipped)
	}
}

// TestStoreMountGIDDefault 只声明 uid 时属组缺省取 uid（保持 uid:uid 行为）
func TestStoreMountGIDDefault(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema   = "gopanel.store/v1"
ident    = "demo"
[[volumes]]
host      = "./data"
container = "/app/data"
uid       = 10001
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	plans, _ := planStoreMounts(spec.Volumes, filepath.Join(t.TempDir(), "demo"))
	if len(plans) != 1 || plans[0].gid != 10001 {
		t.Fatalf("未声明 gid 时应缺省取 uid: %+v", plans)
	}
}

// TestPrepareStoreMountDirs 挂载目录准备：补齐目录、递归调整属主、失败仅告警
func TestPrepareStoreMountDirs(t *testing.T) {
	workDir := t.TempDir()
	logs := filepath.Join(workDir, "logs")
	uid := os.Getuid()

	logsOut, warnings := prepareStoreMountDirs([]StoreMountPlan{
		{Host: "./logs", Dir: logs, UID: strconv.Itoa(uid), GID: strconv.Itoa(uid), uid: uid, gid: uid},
	})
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
	if _, warnings = prepareStoreMountDirs([]StoreMountPlan{
		{Host: "./logs", Dir: logs, UID: strconv.Itoa(uid), GID: strconv.Itoa(uid), uid: uid, gid: uid},
	}); len(warnings) != 0 {
		t.Fatalf("二次准备不应告警: %v", warnings)
	}
	if got := fileOwnerUID(t, nested); got != uid {
		t.Fatalf("目录内文件属主应为 %d，实际 %d", uid, got)
	}
	if got := fileOwnerGID(t, nested); got != uid {
		t.Fatalf("目录内文件属组应为 %d，实际 %d", uid, got)
	}

	// 失败路径：父级是文件时无法建目录，只应产生告警而不中断
	blocker := filepath.Join(workDir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("写入阻塞文件失败: %v", err)
	}
	_, warnings = prepareStoreMountDirs([]StoreMountPlan{
		{Host: "./blocker/data", Dir: filepath.Join(blocker, "data"), UID: strconv.Itoa(uid), uid: uid, gid: uid},
	})
	if len(warnings) != 1 {
		t.Fatalf("不可创建的挂载目录应产生告警: %v", warnings)
	}
}

// TestStoreMountGroupOnly 只声明属组时保留原属主，仅调整属组
func TestStoreMountGroupOnly(t *testing.T) {
	workDir := t.TempDir()
	dir := filepath.Join(workDir, "g")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	beforeUID := fileOwnerUID(t, dir)
	gid := os.Getgid() // 调整到当前用户主组：非 root 下无需特权也可变更
	_, warnings := prepareStoreMountDirs([]StoreMountPlan{
		{Host: "./g", Dir: dir, GID: strconv.Itoa(gid), uid: -1, gid: gid},
	})
	if len(warnings) != 0 {
		t.Fatalf("仅调整属组不应告警: %v", warnings)
	}
	if got := fileOwnerGID(t, dir); got != gid {
		t.Fatalf("属组应为 %d，实际 %d", gid, got)
	}
	if got := fileOwnerUID(t, dir); got != beforeUID {
		t.Fatalf("仅调整属组时属主应保持不变 %d，实际 %d", beforeUID, got)
	}
}

// TestFormatStoreMountLogs 挂载处理日志汇总
func TestFormatStoreMountLogs(t *testing.T) {
	if got := formatStoreMountLogs(nil, nil); strings.Compare(got, ``) != 0 {
		t.Fatalf("无处理结果应返回空串: %q", got)
	}
	out := formatStoreMountLogs([]string{`挂载目录 ./logs 属主已设为 10001:10001`}, []string{`调整失败`})
	if !containsAll(out, storeMountLogPrefix, storeMountWarningPrefix, `10001:10001`) {
		t.Fatalf("日志汇总不符:\n%s", out)
	}
}

// TestBuildInstallPlanExposesMounts 安装计划应带出挂载目录权限清单
func TestBuildInstallPlanExposesMounts(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	spec := mountSpecTOML + "\ncompose = \"services: {}\"\n"
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if len(plan.Mounts) != 3 || strings.Compare(plan.Mounts[0].UID, `10001`) != 0 || strings.Compare(plan.Mounts[1].UID, `1000`) != 0 || strings.Compare(plan.Mounts[2].UID, `root`) != 0 {
		t.Fatalf("计划未带出挂载权限清单: %+v", plan.Mounts)
	}
	if len(plan.Warnings) == 0 {
		t.Fatalf("越界路径等挂载应产生提示: %+v", plan.Warnings)
	}
}

// TestParseStoreAppRejectsInvalidOwner 非法属主 / 属组声明（特殊符号、符号号码等）解析时拒绝
func TestParseStoreAppRejectsInvalidOwner(t *testing.T) {
	cases := []string{
		`uid = "a:b"`,  // 冒号（chown 分隔符）
		`uid = "a/b"`,  // 斜杠
		`uid = "a b"`,  // 空格
		`uid = "-1"`,   // 负号起步
		`uid = "+100"`, // 正号
		`uid = "1a"`,   // 数字开头（既非纯数字也非合法名称）
		`uid = "a@b"`,  // @
		`uid = "管理员"`,  // 非英文
		`gid = "a.b"`,  // 点
		`gid = "a\\b"`, // 反斜杠
	}
	for _, tc := range cases {
		spec := "schema = \"gopanel.store/v1\"\nident = \"x\"\n[[volumes]]\nhost = \"./d\"\ncontainer = \"/d\"\n" + tc + "\n"
		if _, err := ParseStoreApp([]byte(spec)); err == nil {
			t.Fatalf("应拒绝非法属主声明 %s", tc)
		}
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

// fileOwnerGID 读取文件属组 gid
func fileOwnerGID(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("读取文件信息失败: %v", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("当前平台不支持读取属组信息")
	}
	return int(stat.Gid)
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
