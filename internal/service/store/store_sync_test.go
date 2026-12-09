// store_sync_test.go 配置初始化（[volumes.sync]）：解析校验、规划与目标路径计算。
package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestParseStoreAppMountSync 声明解析：合法声明进入 StoreMount；
// skip 关闭；缺 from / 非绝对路径 / 与容器路径无包含关系 / require 与 optional
// 同时为真一律在解析阶段拒绝
func TestParseStoreAppMountSync(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema   = "gopanel.store/v1"
ident    = "nginx"
name     = "NGINX"

[[volumes]]
host      = "./conf.d"
container = "/etc/nginx/conf.d"
[volumes.sync]
from = "/etc/nginx/conf.d"

[[volumes]]
host      = "./data"
container = "/app/data"
[volumes.sync]
skip = true

[[volumes]]
host      = "./conf"
container = "/app/conf"
[volumes.sync]
from     = "/app/conf"
require  = true

[[volumes]]
host      = "./plain"
container = "/app/plain"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if strings.Compare(spec.Volumes[0].SyncFrom, `/etc/nginx/conf.d`) != 0 || spec.Volumes[0].SyncRequired {
		t.Fatalf("同步声明解析失败: %+v", spec.Volumes[0])
	}
	if strings.Compare(spec.Volumes[1].SyncFrom, ``) != 0 {
		t.Fatalf("skip = true 应关闭同步: %+v", spec.Volumes[1])
	}
	if strings.Compare(spec.Volumes[2].SyncFrom, `/app/conf`) != 0 || !spec.Volumes[2].SyncRequired {
		t.Fatalf("require 声明解析失败: %+v", spec.Volumes[2])
	}
	if strings.Compare(spec.Volumes[3].SyncFrom, ``) != 0 {
		t.Fatalf("未声明 sync 的挂载不应同步: %+v", spec.Volumes[3])
	}
}

// TestParseStoreAppMountSyncInvalid 非法同步声明在解析阶段被拒绝
func TestParseStoreAppMountSyncInvalid(t *testing.T) {
	cases := map[string]string{
		`缺 from`: `
[[volumes]]
host      = "./conf"
container = "/app/conf"
[volumes.sync]
skip = false
`,
		`from 非绝对路径`: `
[[volumes]]
host      = "./conf"
container = "/app/conf"
[volumes.sync]
from = "app/conf"
`,
		`无包含关系`: `
[[volumes]]
host      = "./conf"
container = "/app/conf"
[volumes.sync]
from = "/etc/nginx"
`,
		`require 与 optional 冲突`: `
[[volumes]]
host      = "./conf"
container = "/app/conf"
[volumes.sync]
from     = "/app/conf"
require  = true
optional = true
`,
	}
	for name, body := range cases {
		spec := "schema = \"gopanel.store/v1\"\nident = \"demo\"\n" + body
		if _, err := ParseStoreApp([]byte(spec)); err == nil {
			t.Fatalf("%s：应解析失败", name)
		}
	}
}

// TestPlanStoreSyncs 规划：宿主机缺失才纳入；相对路径基于工作目录；
// 源在挂载点之下时只取该文件；宿主机已存在的内容一律跳过
func TestPlanStoreSyncs(t *testing.T) {
	workDir := t.TempDir()
	mounts := []StoreMount{
		// 目录挂载 + 目录同步：整目录复制
		{Host: `./conf.d`, Container: `/etc/nginx/conf.d`, SyncFrom: `/etc/nginx/conf.d`},
		// 已存在的宿主机目录：跳过
		{Host: `./exists`, Container: `/app/exists`, SyncFrom: `/app/exists`},
		// 目录挂载 + 只取其中一份文件
		{Host: `./sites`, Container: `/etc/nginx/conf.d`,
			SyncFrom: `/etc/nginx/conf.d/default.conf`, SyncRequired: true},
	}
	if err := os.MkdirAll(filepath.Join(workDir, `exists`), 0o755); err != nil {
		t.Fatalf("准备已存在目录失败: %v", err)
	}
	ops, notes := planStoreSyncs(mounts, workDir, nil)
	if len(notes) != 0 {
		t.Fatalf("不应产生跳过说明: %v", notes)
	}
	if len(ops) != 2 {
		t.Fatalf("应规划 2 条同步（已存在的目录跳过）: %+v", ops)
	}
	if strings.Compare(ops[0].Dir, filepath.Join(workDir, `conf.d`)) != 0 || strings.Compare(ops[0].Source, `/etc/nginx/conf.d`) != 0 {
		t.Fatalf("目录挂载同步目标错误: %+v", ops[0])
	}
	// 源在挂载点之下：目标 = 挂载点 + 相对路径
	want := filepath.Join(workDir, `sites`, `default.conf`)
	if strings.Compare(ops[1].Dir, want) != 0 || strings.Compare(ops[1].Source, `/etc/nginx/conf.d/default.conf`) != 0 || !ops[1].Required {
		t.Fatalf("单文件同步目标错误: %+v（期望 %s）", ops[1], want)
	}
}

// TestPlanStoreSyncsNotContained 容器路径与源路径没有包含关系时跳过并给出说明
func TestPlanStoreSyncsNotContained(t *testing.T) {
	workDir := t.TempDir()
	mounts := []StoreMount{
		{Host: `./nginx.conf`, Container: `/etc/nginx/nginx.conf`, SyncFrom: `/etc/nginx/conf.d/default.conf`},
	}
	ops, notes := planStoreSyncs(mounts, workDir, nil)
	if len(ops) != 0 || len(notes) != 1 {
		t.Fatalf("无包含关系的声明应跳过并给出说明: ops=%+v notes=%v", ops, notes)
	}
}

// TestPlanStoreSyncsUserOverride 用户改写的宿主机路径优先于 spec 声明
func TestPlanStoreSyncsUserOverride(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 路径语义（目标环境 Linux），Windows 下跳过")
	}
	workDir := t.TempDir()
	mounts := []StoreMount{
		{Host: `./conf`, Container: `/app/conf`, SyncFrom: `/app/conf`},
	}
	ops, _ := planStoreSyncs(mounts, workDir, map[string]string{`/app/conf`: `/srv/custom/conf`})
	if len(ops) != 1 || strings.Compare(ops[0].Dir, `/srv/custom/conf`) != 0 || strings.Compare(ops[0].Host, `/srv/custom/conf`) != 0 {
		t.Fatalf("应落在用户改写后的宿主机路径: %+v", ops)
	}
}

// TestStoreSyncRel 相对路径计算：自身为空串，子路径带斜杠分隔
func TestStoreSyncRel(t *testing.T) {
	if rel, ok := storeSyncRel(`/a/b`, `/a/b`); !ok || strings.Compare(rel, ``) != 0 {
		t.Fatalf("自身应得到空相对路径: %q %v", rel, ok)
	}
	if rel, ok := storeSyncRel(`/a/b`, `/a/b/c/d.conf`); !ok || strings.Compare(rel, `c/d.conf`) != 0 {
		t.Fatalf("子路径相对计算错误: %q", rel)
	}
	if _, ok := storeSyncRel(`/a/b`, `/a/bc`); ok {
		t.Fatalf("前缀相同但不是子目录，不应误判")
	}
}

// TestFormatStoreSyncLogs 日志汇总：日志与告警各带前缀
func TestFormatStoreSyncLogs(t *testing.T) {
	out := formatStoreSyncLogs([]string{`已初始化 /srv/conf`}, []string{`某条失败`})
	if !strings.Contains(out, `[配置初始化] 已初始化 /srv/conf`) ||
		!strings.Contains(out, `[配置初始化] 警告: 某条失败`) {
		t.Fatalf("日志汇总格式错误:\n%s", out)
	}
	if strings.Compare(formatStoreSyncLogs(nil, nil), ``) != 0 {
		t.Fatalf("空输入应返回空串")
	}
}
