// store_image_tag_option_test.go 安装版本 == 镜像标签：历史描述里独立的
// 「镜像标签」参数被识别、覆盖，界面不再出现第二个下拉。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// legacyTagOptionSpecTOML 镜像 tag 由独立参数决定的历史描述（与线上 dns-go 同构）
const legacyTagOptionSpecTOML = `
schema  = "gopanel.store/v1"
ident   = "ddns-go"
name    = "DDNS-Go"
version = "3.5.0"

compose = """
services:
  app:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "DNSGO_TAG"
label   = "镜像标签"
type    = "select"
default = "latest"

[[channels]]
name    = "stable"
default = true
image   = "docker.cnb.cool/owner/ddns-go/server:${DNSGO_TAG}"
`

func legacyTagOptionApp() *storedata.App {
	return &storedata.App{
		RepoKey: `official`, Ident: `ddns-go`, Name: `DDNS-Go`, Version: `3.5.0`,
		Repository: `https://cnb.cool/owner/ddns-go`, Spec: legacyTagOptionSpecTOML,
	}
}

func parseLegacyTagOptionSpec(t *testing.T) *StoreAppSpec {
	t.Helper()
	spec, err := ParseStoreApp([]byte(legacyTagOptionSpecTOML))
	if err != nil {
		t.Fatalf("解析描述失败: %v", err)
	}
	return spec
}

// TestStoreImageTagOptionKeys 从渠道镜像的 tag 段识别出参数键。
func TestStoreImageTagOptionKeys(t *testing.T) {
	spec := parseLegacyTagOptionSpec(t)
	keys := storeImageTagOptionKeys(spec)
	if len(keys) != 1 || strings.Compare(keys[0], `DNSGO_TAG`) != 0 {
		t.Fatalf("应识别出 DNSGO_TAG，实际 %v", keys)
	}
	// 无独立标签参数的应用（现代描述用内置 STORE_IMAGE_TAG）不产生隐藏项
	modern := &StoreAppSpec{Channels: []StoreChannel{{Image: `docker.cnb.cool/o/a:${STORE_IMAGE_TAG}`}}}
	if got := storeImageTagOptionKeys(modern); len(got) != 0 {
		t.Fatalf("内置变量不应被识别为动态参数: %v", got)
	}
}

// TestStoreImageTagVarName tag 段占位符解析（含 registry 端口与静态 tag 的边界）。
func TestStoreImageTagVarName(t *testing.T) {
	cases := []struct {
		image string
		want  string
		ok    bool
	}{
		{`docker.cnb.cool/o/a:${DNSGO_TAG}`, `DNSGO_TAG`, true},
		{`reg.example.com:5000/o/a:${TAG}`, `TAG`, true},
		{`reg.example.com:5000/o/a`, ``, false}, // 冒号是端口
		{`docker.cnb.cool/o/a:latest`, ``, false},
		{`docker.cnb.cool/o/a:${REPO}:${TAG}`, `TAG`, true}, // tag 段是单个占位
		{`docker.cnb.cool/o/a:${TAG}-alpine`, ``, false},    // 带后缀的复合 tag 不接管
		{`nginx:latest`, ``, false},
	}
	for _, tc := range cases {
		got, ok := storeImageTagVarName(tc.image)
		if strings.Compare(got, tc.want) != 0 || ok != tc.ok {
			t.Fatalf("%q → (%q,%v)，期望 (%q,%v)", tc.image, got, ok, tc.want, tc.ok)
		}
	}
}

// TestApplyStoreImageTagVars 安装版本覆盖独立标签参数（滚动标签优先）。
func TestApplyStoreImageTagVars(t *testing.T) {
	spec := parseLegacyTagOptionSpec(t)
	vars := map[string]string{`DNSGO_TAG`: `latest`, `STORE_APP_VERSION`: `3.5.0`}
	applyStoreImageTagVars(spec, vars, StoreChannelStable, `v1.9.1`)
	if strings.Compare(vars[`DNSGO_TAG`], `v1.9.1`) != 0 {
		t.Fatalf("稳定版应跟随安装版本，实际 %q", vars[`DNSGO_TAG`])
	}
	dev := &StoreAppSpec{
		Options: spec.Options,
		Channels: []StoreChannel{
			{Name: StoreChannelStable, Image: `docker.cnb.cool/o/a:${DNSGO_TAG}`},
			{Name: StoreChannelDev, Image: `docker.cnb.cool/o/a:${DNSGO_TAG}`, Tag: `dev`},
		},
	}
	applyStoreImageTagVars(dev, vars, StoreChannelDev, `v1.9.1`)
	if strings.Compare(vars[`DNSGO_TAG`], `dev`) != 0 {
		t.Fatalf("滚动标签渠道应固定 dev，实际 %q", vars[`DNSGO_TAG`])
	}
}

// TestPreviewUsesSelectedVersionAsImageTag 预览地址与回显参数都以安装版本为准。
func TestPreviewUsesSelectedVersionAsImageTag(t *testing.T) {
	view, err := (&StoreService{}).PreviewStoreChannelImageTag(
		legacyTagOptionApp(), StoreChannelStable,
		map[string]string{`DNSGO_TAG`: `latest`}, `v1.9.1`)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if !strings.HasSuffix(view.Image, `:v1.9.1`) {
		t.Fatalf("预览镜像 tag 应为安装版本，实际 %q", view.Image)
	}
	found := false
	for _, item := range view.Values {
		if strings.Compare(item.Key, `DNSGO_TAG`) == 0 {
			found = true
			if strings.Compare(item.Value, `v1.9.1`) != 0 {
				t.Fatalf("回显的镜像标签参数应被覆盖为 v1.9.1，实际 %q", item.Value)
			}
		}
	}
	if !found {
		t.Fatalf("预览应回显 DNSGO_TAG，实际 %+v", view.Values)
	}
}

// TestInstallPlanUsesSelectedVersionAsImageTag 安装计划的变量与编排同样统一。
func TestInstallPlanUsesSelectedVersionAsImageTag(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceRegistry,
		Tags: []StoreRepoTag{{Name: `v1.9.1`}},
	}, nil)
	plan, err := (&StoreService{}).BuildInstallPlan(legacyTagOptionApp(), &StoreApplyRequest{
		Ident: `ddns-go`, Version: `v1.9.1`,
		Values: map[string]string{`DNSGO_TAG`: `latest`},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if strings.Compare(plan.Vars[`DNSGO_TAG`], `v1.9.1`) != 0 {
		t.Fatalf("安装变量应被安装版本覆盖，实际 %q", plan.Vars[`DNSGO_TAG`])
	}
	if image := plan.Vars[storeVarChannelImage]; !strings.HasSuffix(image, `:v1.9.1`) {
		t.Fatalf("安装镜像应为所选版本，实际 %q", image)
	}
	// 编排里 image: ${CHANNEL_IMAGE} 由 .env 插值，变量表才是真实镜像来源
	if !strings.Contains(plan.Compose, `${CHANNEL_IMAGE}`) {
		t.Fatalf("编排应引用 CHANNEL_IMAGE: %s", plan.Compose)
	}
}

// TestStoreAppViewImageTagKeys 应用详情把被接管的参数键下发给前端（用于隐藏第二个下拉）。
func TestStoreAppViewImageTagKeys(t *testing.T) {
	app := legacyTagOptionApp()
	spec := parseLegacyTagOptionSpec(t)
	view := (&StoreService{}).toViewWithRepo(app, spec, nil)
	if len(view.ImageTagKeys) != 1 || strings.Compare(view.ImageTagKeys[0], `DNSGO_TAG`) != 0 {
		t.Fatalf("应用详情应下发 image_tag_keys，实际 %v", view.ImageTagKeys)
	}
}
