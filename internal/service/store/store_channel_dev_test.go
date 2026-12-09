package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// devChannelSpecTOML 声明开发版的描述：渠道镜像统一引用 ${STORE_IMAGE_TAG}，
// 不再声明独立的「镜像标签」参数。
const devChannelSpecTOML = `
schema   = "gopanel.store/v1"
ident    = "demo"
name     = "Demo"
version  = "3.5.0"
category = "工具"
dev      = true
dev_tag  = "dev"

compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "DEMO_IMAGE"
label   = "镜像源"
type    = "string"
default = "docker.cnb.cool/demo/demo"

[[channels]]
name    = "stable"
default = true
image   = "${DEMO_IMAGE}:${STORE_IMAGE_TAG}"
`

// TestParseStoreAppDevChannel 开启开发版：自动补充 dev 渠道并带上滚动标签
func TestParseStoreAppDevChannel(t *testing.T) {
	spec, err := ParseStoreApp([]byte(devChannelSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if !spec.DevEnabled || strings.Compare(spec.DevTag, `dev`) != 0 {
		t.Fatalf("开发版声明未生效: enabled=%v tag=%q", spec.DevEnabled, spec.DevTag)
	}
	if len(spec.Channels) != 2 {
		t.Fatalf("应自动补充开发版渠道，实际 %+v", spec.Channels)
	}
	dev := ResolveStoreChannel(spec, StoreChannelDev)
	if strings.Compare(dev.Tag, `dev`) != 0 || strings.Compare(dev.Label, `开发版`) != 0 {
		t.Fatalf("开发版渠道不符: %+v", dev)
	}
	if strings.Compare(dev.Image, ResolveStoreChannel(spec, StoreChannelStable).Image) != 0 {
		t.Fatalf("未单独声明镜像时应沿用缺省渠道模板: %+v", dev)
	}
	if !DefaultStoreChannel(spec).Default || strings.Compare(DefaultStoreChannel(spec).Name, StoreChannelStable) != 0 {
		t.Fatalf("缺省渠道应仍为稳定版: %+v", DefaultStoreChannel(spec))
	}
}

// TestParseStoreAppDevChannelRequiresTag 开启开发版必须给出滚动标签
func TestParseStoreAppDevChannelRequiresTag(t *testing.T) {
	broken := strings.Replace(devChannelSpecTOML, `dev_tag  = "dev"`, ``, 1)
	if _, err := ParseStoreApp([]byte(broken)); err == nil {
		t.Fatal("开启开发版但缺 dev_tag 时应解析失败")
	}
}

// TestParseStoreAppDevTagInvalid 滚动标签必须是合法镜像 tag
func TestParseStoreAppDevTagInvalid(t *testing.T) {
	for _, tag := range []string{`-bad`, `.bad`, `bad tag`, `bad:tag`} {
		spec := strings.Replace(devChannelSpecTOML, `dev_tag  = "dev"`, `dev_tag  = "`+tag+`"`, 1)
		if _, err := ParseStoreApp([]byte(spec)); err == nil {
			t.Fatalf("非法滚动标签 %q 应解析失败", tag)
		}
	}
}

// TestParseStoreAppDevChannelExplicit 已声明开发版渠道：未写 tag 时用 dev_tag 补齐，
// 且不再重复自动生成渠道
func TestParseStoreAppDevChannelExplicit(t *testing.T) {
	spec := devChannelSpecTOML + "\n[[channels]]\nname  = \"dev\"\nimage = \"${DEMO_IMAGE}:${STORE_IMAGE_TAG}\"\n"
	parsed, err := ParseStoreApp([]byte(spec))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if dev := ResolveStoreChannel(parsed, StoreChannelDev); strings.Compare(dev.Tag, `dev`) != 0 {
		t.Fatalf("已声明的开发版渠道应补上滚动标签: %+v", dev)
	}
	if len(parsed.Channels) != 2 {
		t.Fatalf("不应重复补充开发版渠道: %+v", parsed.Channels)
	}
}

// TestParseStoreAppDevTagWithoutSwitch 只写 dev_tag 不写 dev：拒绝半套配置
func TestParseStoreAppDevTagWithoutSwitch(t *testing.T) {
	spec := strings.Replace(devChannelSpecTOML, `dev      = true`, ``, 1)
	if _, err := ParseStoreApp([]byte(spec)); err == nil {
		t.Fatal("声明 dev_tag 但未开启 dev 时应解析失败")
	}
}

// TestStoreImageTagFollowsChannel 稳定版跟随版本 tag，开发版跟随滚动标签
func TestStoreImageTagFollowsChannel(t *testing.T) {
	spec, err := ParseStoreApp([]byte(devChannelSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	vars, _ := BuildStoreVars(spec, nil, nil)
	vars[builtinStoreVarPrefix+`APP_VERSION`] = `v1.0.0`

	ApplyStoreChannelVars(spec, StoreChannelStable, vars)
	if strings.Compare(vars[storeVarImageTag], `v1.0.0`) != 0 || strings.Compare(vars[storeVarChannelImage], `docker.cnb.cool/demo/demo:v1.0.0`) != 0 {
		t.Fatalf("稳定版应跟随版本 tag: tag=%q image=%q", vars[storeVarImageTag], vars[storeVarChannelImage])
	}

	ApplyStoreChannelVars(spec, StoreChannelDev, vars)
	if strings.Compare(vars[storeVarImageTag], `dev`) != 0 || strings.Compare(vars[storeVarChannelImage], `docker.cnb.cool/demo/demo:dev`) != 0 {
		t.Fatalf("开发版应跟随滚动标签: tag=%q image=%q", vars[storeVarImageTag], vars[storeVarChannelImage])
	}
}

// TestBuildInstallPlanDevChannel 开发版安装：忽略版本 tag，记录滚动标签版本
func TestBuildInstallPlanDevChannel(t *testing.T) {
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `3.5.0`, Spec: devChannelSpecTOML}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident: `demo`, Channel: StoreChannelDev, Version: `v1.0.0`,
	})
	if err != nil {
		t.Fatalf("开发版安装计划生成失败: %v", err)
	}
	if strings.Compare(plan.Vars[storeVarChannelImage], `docker.cnb.cool/demo/demo:dev`) != 0 {
		t.Fatalf("开发版镜像标签未跟随滚动标签: %s", plan.Vars[storeVarChannelImage])
	}
	if strings.Compare(plan.Version, `dev`) != 0 {
		t.Fatalf("开发版安装记录版本应取滚动标签: %s", plan.Version)
	}
}
