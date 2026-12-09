// store_channel_image_tag_test.go 渠道镜像 tag 兜底改写的边界用例。
//
// 覆盖「描述把 tag 写死」的现场（2fauth 的 `2fauth/2fauth:8.0.2`）以及几条
// 不能改写的形态：digest 固定引用、未解出的占位符、非法标签、registry 端口。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestRewriteChannelImageTag 改写规则：有 tag 替换、无 tag 追加、其余形态原样放过
func TestRewriteChannelImageTag(t *testing.T) {
	cases := []struct {
		name    string
		image   string
		tag     string
		want    string
		changed bool
	}{
		{
			name:  `硬编码版本号按所选版本改写`,
			image: `2fauth/2fauth:8.0.2`, tag: `9.0.3`,
			want: `2fauth/2fauth:9.0.3`, changed: true,
		},
		{
			name:  `已一致时不改写（幂等）`,
			image: `2fauth/2fauth:9.0.3`, tag: `9.0.3`,
			want: `2fauth/2fauth:9.0.3`, changed: false,
		},
		{
			name:  `registry 端口不被当成 tag`,
			image: `reg.example.com:5000/owner/app:1.0`, tag: `v2.0.0`,
			want: `reg.example.com:5000/owner/app:v2.0.0`, changed: true,
		},
		{
			name:  `registry 端口 + 无 tag：追加所选版本`,
			image: `reg.example.com:5000/owner/app`, tag: `v2.0.0`,
			want: `reg.example.com:5000/owner/app:v2.0.0`, changed: true,
		},
		{
			name:  `无 tag 段（隐式 latest）追加所选版本`,
			image: `2fauth/2fauth`, tag: `9.0.3`,
			want: `2fauth/2fauth:9.0.3`, changed: true,
		},
		{
			name:  `digest 固定引用不改写`,
			image: `owner/app@sha256:0123456789abcdef`, tag: `9.0.3`,
			want: `owner/app@sha256:0123456789abcdef`, changed: false,
		},
		{
			name:  `未解出的占位符不改写`,
			image: `owner/app:${SOME_TAG}`, tag: `9.0.3`,
			want: `owner/app:${SOME_TAG}`, changed: false,
		},
		{
			name:  `非法标签不改写`,
			image: `owner/app:1.0`, tag: `9 0/3`,
			want: `owner/app:1.0`, changed: false,
		},
		{
			name:  `空标签不改写`,
			image: `owner/app:1.0`, tag: ``,
			want: `owner/app:1.0`, changed: false,
		},
		{
			name:  `空镜像不改写`,
			image: ``, tag: `9.0.3`,
			want: ``, changed: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, changed := rewriteChannelImageTag(c.image, c.tag)
			if strings.Compare(got, c.want) != 0 || changed != c.changed {
				t.Fatalf(`rewriteChannelImageTag(%q, %q) = (%q, %v), want (%q, %v)`,
					c.image, c.tag, got, changed, c.want, c.changed)
			}
		})
	}
}

// TestApplyStoreChannelImageTag 变量表级改写：只动 CHANNEL_IMAGE，缺键时安全返回
func TestApplyStoreChannelImageTag(t *testing.T) {
	vars := map[string]string{
		storeVarChannelImage: `2fauth/2fauth:8.0.2`,
		storeVarImageTag:     `9.0.3`,
	}
	if !applyStoreChannelImageTag(vars, `9.0.3`) {
		t.Fatal(`硬编码 tag 应被改写`)
	}
	if strings.Compare(vars[storeVarChannelImage], `2fauth/2fauth:9.0.3`) != 0 {
		t.Fatalf(`CHANNEL_IMAGE 未对齐所选版本: %q`, vars[storeVarChannelImage])
	}
	// 第二次调用已一致：不应再报告改写（避免重复告警）
	if applyStoreChannelImageTag(vars, `9.0.3`) {
		t.Fatal(`已一致的地址不应重复改写`)
	}
	// 版本未知（平台列表不可用且无滚动标签）：没有依据，保持描述原样
	if applyStoreChannelImageTag(vars, ``) {
		t.Fatal(`版本未知时不应改写`)
	}
	// 缺 CHANNEL_IMAGE / 空变量表：跳过而不是 panic
	if applyStoreChannelImageTag(map[string]string{storeVarImageTag: `9.0.3`}, `9.0.3`) {
		t.Fatal(`缺 CHANNEL_IMAGE 时不应报告改写`)
	}
	if applyStoreChannelImageTag(nil, `9.0.3`) {
		t.Fatal(`空变量表不应报告改写`)
	}
}

// TestPreviewStoreChannelImageHardcodedTag 渠道镜像把 tag 写死时的兜底改写：
// 商店里仍有 `image = "2fauth/2fauth:8.0.2"` 这类历史描述，用户选定版本后
// 预览地址必须跟随所选版本，并标记 tag_overridden（界面据此说明改写原因）。
func TestPreviewStoreChannelImageHardcodedTag(t *testing.T) {
	const specTOML = `
schema  = "gopanel.store/v1"
ident   = "2fauth"
name    = "2FAuth"
version = "8.0.2"

[[channels]]
name    = "stable"
label   = "稳定版"
image   = "2fauth/2fauth:8.0.2"
default = true
`
	svc := &StoreService{}
	app := &storedata.App{Ident: `2fauth`, Version: `8.0.2`, Spec: specTOML}

	tagged, err := svc.PreviewStoreChannelImageTag(app, `stable`, nil, `9.0.3`)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(tagged.Image, `2fauth/2fauth:9.0.3`) != 0 {
		t.Fatalf("写死 tag 的镜像应改写到所选版本: %s", tagged.Image)
	}
	if !tagged.TagOverridden || strings.Compare(tagged.AppliedTag, `9.0.3`) != 0 {
		t.Fatalf("应标记改写与生效标签: overridden=%v tag=%q",
			tagged.TagOverridden, tagged.AppliedTag)
	}

	// 未选定版本：按应用注册版本渲染，地址与描述一致，不算改写（不打扰用户）
	registered, err := svc.PreviewStoreChannelImage(app, `stable`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(registered.Image, `2fauth/2fauth:8.0.2`) != 0 || registered.TagOverridden {
		t.Fatalf("一致时不应标记改写: %+v", registered)
	}
}

// TestPreviewStoreChannelImageTagFollowsTemplate 描述正确引用 `${STORE_IMAGE_TAG}`：
// 地址本来就跟随版本，不应报告「已改写」，界面也就不会多出提示行。
func TestPreviewStoreChannelImageTagFollowsTemplate(t *testing.T) {
	const specTOML = `
schema  = "gopanel.store/v1"
ident   = "demo"
name    = "Demo"
version = "1.0.0"

[[channels]]
name    = "stable"
default = true
image   = "reg.example.com/owner/demo:${STORE_IMAGE_TAG}"
`
	svc := &StoreService{}
	view, err := svc.PreviewStoreChannelImageTag(previewApp(t, specTOML), `stable`, nil, `v1.9.1`)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(view.Image, `reg.example.com/owner/demo:v1.9.1`) != 0 {
		t.Fatalf("地址应跟随所选版本: %s", view.Image)
	}
	if view.TagOverridden || strings.Compare(view.AppliedTag, `v1.9.1`) != 0 {
		t.Fatalf("引用占位符的描述不应标记改写: %+v", view)
	}
}

// TestResolveInstallInputsRewritesHardcodedImageTag 安装链路（第 2 步编排预览与真正
// 安装共用同一份变量表）：描述把 tag 写死时 CHANNEL_IMAGE 必须按所选版本改写，
// 并在计划告警里提示上游修正描述。
func TestResolveInstallInputsRewritesHardcodedImageTag(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`,
		Tags:     []StoreRepoTag{{Name: `9.0.3`}},
	}, nil)
	app := &storedata.App{
		RepoKey: `official`,
		Ident:   `2fauth`,
		Version: `8.0.2`,
		Type:    StoreTypeDocker,
	}
	spec := &StoreAppSpec{
		Ident:   `2fauth`,
		Name:    `2FAuth`,
		Version: `8.0.2`,
		Compose: "services:\n  app:\n    image: ${CHANNEL_IMAGE}\n",
		Channels: []StoreChannel{
			{Name: StoreChannelStable, Image: `2fauth/2fauth:8.0.2`, Default: true},
		},
	}
	inputs, err := resolveInstallInputs(app, spec, &StoreApplyRequest{Version: `9.0.3`}, nil)
	if err != nil {
		t.Fatalf("推导安装输入失败: %v", err)
	}
	if strings.Compare(inputs.version, `9.0.3`) != 0 {
		t.Fatalf("安装版本应为所选 tag，实际 %q", inputs.version)
	}
	if got := inputs.vars[storeVarChannelImage]; strings.Compare(got, `2fauth/2fauth:9.0.3`) != 0 {
		t.Fatalf("CHANNEL_IMAGE 未按所选版本改写: %q", got)
	}
	if !hasStoreWarning(inputs.warnings, `未引用 ${STORE_IMAGE_TAG}`) {
		t.Fatalf("应提示应用描述未引用版本占位符，实际告警 %v", inputs.warnings)
	}
}

// TestResolveInstallInputsKeepsTemplateTag 规范描述（引用 ${STORE_IMAGE_TAG}）：
// 地址随版本走，但不产生「已改写」告警，避免对正确写法发噪音。
func TestResolveInstallInputsKeepsTemplateTag(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`,
		Tags:     []StoreRepoTag{{Name: `v1.9.1`}},
	}, nil)
	app := &storedata.App{
		RepoKey: `official`,
		Ident:   `demo`,
		Version: `1.0.0`,
		Type:    StoreTypeDocker,
	}
	spec := &StoreAppSpec{
		Ident:   `demo`,
		Name:    `Demo`,
		Version: `1.0.0`,
		Compose: "services:\n  app:\n    image: ${CHANNEL_IMAGE}\n",
		Channels: []StoreChannel{
			{Name: StoreChannelStable, Image: `reg.example.com/owner/demo:${STORE_IMAGE_TAG}`, Default: true},
		},
	}
	inputs, err := resolveInstallInputs(app, spec, &StoreApplyRequest{Version: `v1.9.1`}, nil)
	if err != nil {
		t.Fatalf("推导安装输入失败: %v", err)
	}
	if got := inputs.vars[storeVarChannelImage]; strings.Compare(got, `reg.example.com/owner/demo:v1.9.1`) != 0 {
		t.Fatalf("CHANNEL_IMAGE 应跟随所选版本: %q", got)
	}
	if hasStoreWarning(inputs.warnings, `未引用 ${STORE_IMAGE_TAG}`) {
		t.Fatalf("规范描述不应产生改写告警: %v", inputs.warnings)
	}
}

// hasStoreWarning 告警列表里是否包含指定片段（告警文案较长，用片段匹配）
func hasStoreWarning(warnings []string, sub string) bool {
	for _, item := range warnings {
		if strings.Contains(item, sub) {
			return true
		}
	}
	return false
}
