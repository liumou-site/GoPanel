//go:build unix

// 安装时用户挂载配置：合并 spec 默认值、校验、注入编排文件（依赖 Unix 属主语义）。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestEffectiveStoreMountsFallback 未提交挂载配置时按 spec 声明取值
func TestEffectiveStoreMountsFallback(t *testing.T) {
	spec, err := ParseStoreApp([]byte(mountSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	mounts, warnings, err := effectiveStoreMounts(spec, nil)
	if err != nil || len(warnings) != 0 || len(mounts) != len(spec.Volumes) {
		t.Fatalf("空提交应按 spec 声明取值: mounts=%d warnings=%v err=%v", len(mounts), warnings, err)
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
	if strings.Compare(mounts[0].Host, `./mydata`) != 0 || strings.Compare(mounts[0].Container, `/app/logs`) != 0 || strings.Compare(mounts[0].UID, `10001`) != 0 {
		t.Fatalf("改写宿主机路径失败: %+v", mounts[0])
	}
	if strings.Compare(mounts[1].Host, `/srv/extra`) != 0 || strings.Compare(mounts[1].UID, ``) != 0 {
		t.Fatalf("新增挂载无 spec 基线时属主保持为空: %+v", mounts[1])
	}

	// spec 默认项未声明属主 / 属组时沿用 spec 声明（继承场景）
	inherited, _, err := effectiveStoreMounts(spec, []StoreApplyMount{{Host: `./logs2`, Container: `/app/logs`}})
	if err != nil || len(inherited) != 1 || strings.Compare(inherited[0].UID, `10001`) != 0 || strings.Compare(inherited[0].GID, `10001`) != 0 {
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
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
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
	if len(plan.Mounts) != 1 || strings.Compare(plan.Mounts[0].Dir, `/srv/mylogs`) != 0 {
		t.Fatalf("计划应按用户改写的挂载处理: %+v", plan.Mounts)
	}
	if !strings.Contains(plan.Compose, `/srv/mylogs:/app/logs`) {
		t.Fatalf("编排文件应注入用户挂载:\n%s", plan.Compose)
	}
}

// TestEffectiveStoreMountsReadOnlyMerge 只读标记合并：spec 声明 read_only 的挂载
// 在用户未显式指定时沿用声明；显式指定（true / false）以用户为准；新增挂载缺省可读写
func TestEffectiveStoreMountsReadOnlyMerge(t *testing.T) {
	specTOML := `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"

[[volumes]]
host      = "./conf"
container = "/app/conf"
read_only = true

[[volumes]]
host      = "./data"
container = "/app/data"

[[volumes]]
host      = "./assets"
container = "/app/assets"
read_only = true
`
	spec, err := ParseStoreApp([]byte(specTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if !spec.Volumes[0].ReadOnly || spec.Volumes[1].ReadOnly || !spec.Volumes[2].ReadOnly {
		t.Fatalf("spec 只读声明解析失败: %+v", spec.Volumes)
	}
	rw, ro := false, true
	mounts, _, err := effectiveStoreMounts(spec, []StoreApplyMount{
		{Host: `./myconf`, Container: `/app/conf`},                    // 未指定 → 沿用 spec 只读
		{Host: `./mydata`, Container: `/app/data`, ReadOnly: &rw},     // 显式覆盖为可读写
		{Host: `./myassets`, Container: `/app/assets`, ReadOnly: &ro}, // 显式指定只读（与声明一致）
		{Host: `/srv/extra`, Container: `/app/extra`},                 // 新增 → 缺省可读写
	})
	if err != nil {
		t.Fatalf("合并挂载配置失败: %v", err)
	}
	want := []bool{true, false, true, false}
	for i, w := range want {
		if mounts[i].ReadOnly != w {
			t.Fatalf("挂载 %d 只读标记应为 %v: %+v", i, w, mounts[i])
		}
	}
}

// TestInjectStoreVolumesReadOnly 注入时落实只读声明：短语法补 ro 后缀（已有 ro
// 不重复）、长语法补 read_only 字段；未声明只读时不剥离模板自带的 ro
func TestInjectStoreVolumesReadOnly(t *testing.T) {
	compose := `
services:
  app:
    image: demo
    volumes:
      - ./conf:/app/conf
      - ./cache:/app/cache:ro
      - type: bind
        source: ./assets
        target: /app/assets
`
	mounts := []StoreMount{
		{Host: `/srv/conf`, Container: `/app/conf`, ReadOnly: true},
		{Host: `/srv/cache`, Container: `/app/cache`},
		{Host: `/srv/assets`, Container: `/app/assets`, ReadOnly: true},
	}
	out, err := injectStoreVolumes(compose, mounts)
	if err != nil {
		t.Fatalf("注入挂载失败: %v", err)
	}
	if !strings.Contains(out, `/srv/conf:/app/conf:ro`) {
		t.Fatalf("只读挂载应为短语法条目补 ro 后缀:\n%s", out)
	}
	if !strings.Contains(out, `/srv/cache:/app/cache:ro`) {
		t.Fatalf("模板自带 ro 后缀不应被剥离:\n%s", out)
	}
	if !strings.Contains(out, `source: /srv/assets`) || !strings.Contains(out, `read_only: true`) {
		t.Fatalf("只读挂载应为长语法条目补 read_only 字段:\n%s", out)
	}
	if strings.Count(out, `read_only: true`) != 1 {
		t.Fatalf("read_only 字段应恰好出现一次:\n%s", out)
	}
}

// TestBuildInstallPlanSpecReadOnly spec 声明只读、用户未改宿主机路径时，
// 编排文件仍应被注入只读标记（只读声明本身即触发注入，不依赖路径改动）
func TestBuildInstallPlanSpecReadOnly(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	spec := `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"
compose  = '''
services:
  app:
    image: demo
    volumes:
      - ./conf:/app/conf
'''
[[volumes]]
host      = "./conf"
container = "/app/conf"
read_only = true
`
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if !strings.Contains(plan.Compose, `./conf:/app/conf:ro`) {
		t.Fatalf("spec 只读声明应注入编排文件:\n%s", plan.Compose)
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
