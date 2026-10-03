//go:build unix

// 安装时用户挂载配置：合并 spec 默认值、校验、注入编排文件（依赖 Unix 属主语义）。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
)

// TestEffectiveStoreMountsFallback 未提交挂载配置时回退到 spec 声明
func TestEffectiveStoreMountsFallback(t *testing.T) {
	spec, err := ParseStoreApp([]byte(mountSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	mounts, warnings, err := effectiveStoreMounts(spec, nil)
	if err != nil || len(warnings) != 0 || len(mounts) != len(spec.Volumes) {
		t.Fatalf("空提交应回退到 spec 声明: mounts=%d warnings=%v err=%v", len(mounts), warnings, err)
	}
}

// TestEffectiveStoreMountsMerge 用户提交：宿主机路径可改、可新增；spec 默认项
// 未声明属主/属组时沿用 spec；非法属主声明被拒绝
func TestEffectiveStoreMountsMerge(t *testing.T) {
	spec, err := ParseStoreApp([]byte(mountSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	submitted := []StoreApplyMount{
		{Host: "./mydata", Container: "/app/logs", UID: `10001`, GID: `10001`}, // 改写宿主机路径
		{Host: "/srv/extra", Container: "/app/extra"},                          // 新增挂载（无属主声明）
		{Host: "./data"},          // 缺容器路径，忽略
		{Container: "/app/empty"}, // 缺宿主机路径，忽略
	}
	mounts, warnings, err := effectiveStoreMounts(spec, submitted)
	if err != nil {
		t.Fatalf("合并挂载配置失败: %v", err)
	}
	if len(mounts) != 2 || len(warnings) != 0 {
		t.Fatalf("应得到 2 个有效挂载: %+v %v", mounts, warnings)
	}
	if mounts[0].Host != `./mydata` || mounts[0].Container != `/app/logs` || mounts[0].UID != `10001` {
		t.Fatalf("改写宿主机路径失败: %+v", mounts[0])
	}
	if mounts[1].Host != `/srv/extra` || mounts[1].UID != `` {
		t.Fatalf("新增挂载无 spec 基线时属主保持为空: %+v", mounts[1])
	}

	// spec 默认项未声明属主 / 属组时沿用 spec 声明（继承场景）
	inherited, _, err := effectiveStoreMounts(spec, []StoreApplyMount{{Host: `./logs2`, Container: `/app/logs`}})
	if err != nil || len(inherited) != 1 || inherited[0].UID != `10001` || inherited[0].GID != `10001` {
		t.Fatalf("spec 默认项应继承 spec 属主声明: %+v err=%v", inherited, err)
	}

	// 非法属主声明：解析拒绝
	bad := []StoreApplyMount{{Host: "./x", Container: "/x", UID: `a:b`}}
	if _, _, err := effectiveStoreMounts(spec, bad); err == nil {
		t.Fatalf("包含特殊符号的属主声明应被拒绝")
	}
}

// TestInjectStoreVolumes 挂载配置注入编排文件：改写短语法 / 长语法条目，
// 新增挂载追加到第一个服务；保留 ro 后缀
func TestInjectStoreVolumes(t *testing.T) {
	compose := `
services:
  app:
    image: demo
    volumes:
      - ./data:/app/data
      - type: bind
        source: ./logs
        target: /app/logs
`
	mounts := []StoreMount{
		{Host: `/srv/data`, Container: `/app/data`},
		{Host: `/srv/logs`, Container: `/app/logs`},
		{Host: `/srv/extra`, Container: `/app/extra`},
	}
	out, err := injectStoreVolumes(compose, mounts)
	if err != nil {
		t.Fatalf("注入挂载失败: %v", err)
	}
	for _, want := range []string{`/srv/data:/app/data`, `source: /srv/logs`, `target: /app/logs`, `/srv/extra:/app/extra`} {
		if !strings.Contains(out, want) {
			t.Fatalf("注入结果缺少 %s:\n%s", want, out)
		}
	}
}

// TestInjectStoreVolumesRO 改写时保留 :ro 只读后缀；含冒号的宿主路径用长语法
func TestInjectStoreVolumesFlags(t *testing.T) {
	compose := `
services:
  app:
    image: demo
    volumes:
      - ./data:/app/data:ro
`
	out, err := injectStoreVolumes(compose, []StoreMount{{Host: `/srv:data`, Container: `/app/data`}})
	if err != nil {
		t.Fatalf("注入挂载失败: %v", err)
	}
	if !strings.Contains(out, `source: /srv:data`) || !strings.Contains(out, `read_only: true`) {
		t.Fatalf("冒号宿主路径应改用长语法并保留只读:\n%s", out)
	}
}

// TestInjectStoreVolumesBadYAML YAML 解析失败应返回错误（调用方降级不打补丁）
func TestInjectStoreVolumesBadYAML(t *testing.T) {
	if _, err := injectStoreVolumes(`services: [`, []StoreMount{{Host: `./x`, Container: `/x`}}); err == nil {
		t.Fatalf("非法 YAML 应返回错误")
	}
}

// TestBuildInstallPlanAppliesUserMounts 安装计划应体现用户修改的挂载与注入后的 compose
func TestBuildInstallPlanAppliesUserMounts(t *testing.T) {
	spec := `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"
compose  = '''
services:
  app:
    image: demo
    volumes:
      - ./logs:/app/logs
'''
[[volumes]]
host      = "./logs"
container = "/app/logs"
uid       = 10001
gid       = 10001
`
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident: `demo`,
		Mounts: []StoreApplyMount{
			{Host: `/srv/mylogs`, Container: `/app/logs`, UID: `10001`, GID: `10001`},
		},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if len(plan.Mounts) != 1 || plan.Mounts[0].Dir != `/srv/mylogs` {
		t.Fatalf("计划应按用户改写的挂载处理: %+v", plan.Mounts)
	}
	if !strings.Contains(plan.Compose, `/srv/mylogs:/app/logs`) {
		t.Fatalf("编排文件应注入用户挂载:\n%s", plan.Compose)
	}
}

// TestStoreMountAbsoluteDir 绝对路径挂载：面板创建目录（mkdir -p）并仅调整目录本身属主
func TestStoreMountAbsoluteDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "a", "b", "ext") // 绝对路径挂载点（尚不存在）
	gid := os.Getgid()
	plan := StoreMountPlan{Host: dir, Dir: dir, UID: ``, GID: ``, uid: -1, gid: gid, abs: true}
	logs, warnings := prepareStoreMountDirs([]StoreMountPlan{plan})
	if len(warnings) != 0 {
		t.Fatalf("绝对路径挂载准备不应告警: %v", warnings)
	}
	if len(logs) != 1 {
		t.Fatalf("应输出一条处理日志: %v", logs)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("面板应创建绝对路径挂载目录: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("挂载点应为目录")
	}
	if got := fileOwnerGID(t, dir); got != gid {
		t.Fatalf("目录属组应为 %d，实际 %d", gid, got)
	}
}
