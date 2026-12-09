package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// channelSpecTOML 含渠道与架构的应用描述（渠道镜像引用安装参数）
const channelSpecTOML = `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"
version  = "1.0.0"
category = "工具"

compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "DEMO_IMAGE"
label   = "镜像源"
type    = "string"
default = "demo/demo"

[[channels]]
name  = "beta"
label = "测试版"
image = "${DEMO_IMAGE}:beta"

[[channels]]
name    = "stable"
default = true
image   = "${DEMO_IMAGE}:latest"

[[channels]]
name  = "nightly"
image = "${DEMO_IMAGE}:nightly"

[[channels]]
name  = "dev"
image = "${DEMO_IMAGE}:edge"
`

// TestParseStoreAppChannelsAndArch 渠道与架构解析：非法渠道丢弃、缺省唯一、架构别名归一
func TestParseStoreAppChannelsAndArch(t *testing.T) {
	spec, err := ParseStoreApp([]byte(specWithArch(`x86_64`, `arm64`, `amd64`, `mips`, `amd64`)))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Channels) != 3 {
		t.Fatalf("非法渠道应被丢弃，实际 %d 个: %+v", len(spec.Channels), spec.Channels)
	}
	defaults := 0
	for _, ch := range spec.Channels {
		if ch.Default {
			defaults++
			if strings.Compare(ch.Name, StoreChannelStable) != 0 {
				t.Fatalf("缺省渠道应为 stable: %+v", ch)
			}
		}
	}
	if defaults != 1 {
		t.Fatalf("缺省渠道应唯一，实际 %d 个", defaults)
	}
	// 未自定义 label 的渠道取内置中文名
	if got := ResolveStoreChannel(spec, StoreChannelDev).Label; strings.Compare(got, `开发版`) != 0 {
		t.Fatalf("渠道内置中文名不符: %s", got)
	}
	// 架构：别名归一（x86_64 → amd64）+ 去重；未知取值原样保留，避免误判为不限架构
	want := []string{`amd64`, `arm64`, `mips`}
	if len(spec.Arch) != len(want) {
		t.Fatalf("架构归一异常: %+v", spec.Arch)
	}
	for i, arch := range want {
		if strings.Compare(spec.Arch[i], arch) != 0 {
			t.Fatalf("架构归一异常: %+v", spec.Arch)
		}
	}
}

// specWithArch 在应用描述根级插入 arch 字段（TOML 顶层键必须位于任何表头之前）
func specWithArch(archs ...string) string {
	quoted := make([]string, 0, len(archs))
	for _, arch := range archs {
		quoted = append(quoted, `"`+arch+`"`)
	}
	return strings.Replace(channelSpecTOML,
		`category = "工具"`,
		`category = "工具"`+"\n"+`arch     = [`+strings.Join(quoted, `, `)+`]`, 1)
}

// TestNormalizeStoreChannelsFallback 未声明渠道时回退为单个稳定版渠道
func TestNormalizeStoreChannelsFallback(t *testing.T) {
	spec, err := ParseStoreApp([]byte("schema = \"gopanel.store/v1\"\nident = \"plain\"\nname = \"Plain\"\n"))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Channels) != 1 {
		t.Fatalf("未声明渠道应回退单渠道: %+v", spec.Channels)
	}
	channel := spec.Channels[0]
	if strings.Compare(channel.Name, StoreChannelStable) != 0 || !channel.Default || strings.Compare(channel.Label, `稳定版`) != 0 {
		t.Fatalf("回退渠道不符: %+v", channel)
	}
}

// TestApplyStoreChannelVars 渠道变量注入：CHANNEL_IMAGE 会渲染其中的安装参数引用
func TestApplyStoreChannelVars(t *testing.T) {
	spec, err := ParseStoreApp([]byte(channelSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	vars, _ := BuildStoreVars(spec, nil, nil)

	stable := ApplyStoreChannelVars(spec, ``, vars)
	if strings.Compare(stable.Name, StoreChannelStable) != 0 {
		t.Fatalf("空渠道应取缺省渠道: %+v", stable)
	}
	if strings.Compare(vars[storeVarChannelImage], `demo/demo:latest`) != 0 {
		t.Fatalf("缺省渠道镜像渲染异常: %s", vars[storeVarChannelImage])
	}
	if strings.Compare(vars[storeVarChannelLabel], `稳定版`) != 0 {
		t.Fatalf("缺省渠道标签异常: %s", vars[storeVarChannelLabel])
	}

	dev := ApplyStoreChannelVars(spec, `dev`, vars)
	if strings.Compare(dev.Name, StoreChannelDev) != 0 || strings.Compare(vars[storeVarChannelImage], `demo/demo:edge`) != 0 {
		t.Fatalf("开发版渠道渲染异常: %+v %s", dev, vars[storeVarChannelImage])
	}
}

// TestCheckStoreChannel 渠道校验：空值与合法值通过，未声明渠道报错
func TestCheckStoreChannel(t *testing.T) {
	spec, err := ParseStoreApp([]byte(channelSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	for _, name := range []string{``, StoreChannelStable, `BETA`} {
		if err := CheckStoreChannel(spec, name); err != nil {
			t.Fatalf("合法渠道 %q 不应报错: %v", name, err)
		}
	}
	if err := CheckStoreChannel(spec, `canary`); err == nil {
		t.Fatal("未声明的渠道应报错")
	}
}

// TestCheckStoreArch 架构门禁：未声明不限、命中放行、未命中拦截
func TestCheckStoreArch(t *testing.T) {
	host := HostArch()
	unlimited, err := ParseStoreApp([]byte("schema = \"gopanel.store/v1\"\nident = \"x\"\nname = \"X\"\n"))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if err := CheckStoreArch(unlimited); err != nil {
		t.Fatalf("未声明架构应放行: %v", err)
	}

	matched, err := ParseStoreApp([]byte(specWithArch(host)))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if err := CheckStoreArch(matched); err != nil {
		t.Fatalf("命中主机架构应放行: %v", err)
	}

	unsupported, err := ParseStoreApp([]byte(specWithArch(`mips64`)))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if err := CheckStoreArch(unsupported); err == nil {
		t.Fatal("不支持的架构应被拦截")
	}
}

// TestBuildInstallPlanGate 安装计划：渠道选择生效，架构不支持与非法渠道被拦截
func TestBuildInstallPlanGate(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	host := HostArch()
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: specWithArch(host)}
	svc := &StoreService{}

	plan, err := svc.BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if strings.Compare(plan.Vars[storeVarChannelImage], `demo/demo:latest`) != 0 {
		t.Fatalf("缺省渠道镜像不符: %s", plan.Vars[storeVarChannelImage])
	}
	if strings.Compare(plan.Vars[storeVarChannel], StoreChannelStable) != 0 {
		t.Fatalf("缺省渠道变量不符: %s", plan.Vars[storeVarChannel])
	}

	devPlan, err := svc.BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`, Channel: `dev`})
	if err != nil {
		t.Fatalf("按开发版生成安装计划失败: %v", err)
	}
	if strings.Compare(devPlan.Vars[storeVarChannelImage], `demo/demo:edge`) != 0 {
		t.Fatalf("开发版镜像不符: %s", devPlan.Vars[storeVarChannelImage])
	}

	if _, err := svc.BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`, Channel: `canary`}); err == nil {
		t.Fatal("未声明的渠道应被拦截")
	}

	unsupported := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Spec: specWithArch(`mips64`)}
	if _, err := svc.BuildInstallPlan(unsupported, &StoreApplyRequest{Ident: `demo`}); err == nil {
		t.Fatal("不支持的架构应被拦截")
	}
}

// TestWrapStoreList 逗号包围列表编解码（避免 arm 误命中 arm64）
func TestWrapStoreList(t *testing.T) {
	if got := wrapStoreList(nil); strings.Compare(got, ``) != 0 {
		t.Fatalf("空列表应返回空串: %q", got)
	}
	if got := wrapStoreList([]string{`amd64`, `arm64`}); strings.Compare(got, `,amd64,arm64,`) != 0 {
		t.Fatalf("编码不符: %s", got)
	}
	list := unwrapStoreList(`,amd64,arm64,`)
	if len(list) != 2 || strings.Compare(list[0], `amd64`) != 0 || strings.Compare(list[1], `arm64`) != 0 {
		t.Fatalf("解码不符: %+v", list)
	}
	if got := unwrapStoreList(`amd64`); len(got) != 1 || strings.Compare(got[0], `amd64`) != 0 {
		t.Fatalf("兼容无逗号写法失败: %+v", got)
	}
}
