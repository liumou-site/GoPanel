package service

import (
	"testing"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
)

// previewSpecTOML 渠道镜像引用安装参数（镜像源 + 标签），用于验证第 1 步地址预览
const previewSpecTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"

compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "MIRROR"
label   = "镜像源"
type    = "string"
default = "reg.example.com/owner"

[[options]]
name    = "TAG"
label   = "标签"
type    = "string"
default = "1.0"

[[channels]]
name    = "stable"
default = true
image   = "${MIRROR}/demo:${TAG}"

[[channels]]
name    = "beta"
image   = "${MIRROR}/demo:beta"
`

func previewApp(t *testing.T, specTOML string) *storedata.App {
	t.Helper()
	return &storedata.App{Ident: `demo`, Version: `1.0.0`, Spec: specTOML}
}

// TestPreviewStoreChannelImageDefault 未传参数时取声明默认值渲染完整地址
func TestPreviewStoreChannelImageDefault(t *testing.T) {
	svc := &StoreService{}
	view, err := svc.PreviewStoreChannelImage(previewApp(t, previewSpecTOML), ``, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if view.Channel != `stable` || view.ChannelName != `稳定版` {
		t.Fatalf("应回退缺省渠道 stable，实际 %q/%q", view.Channel, view.ChannelName)
	}
	if view.Image != `reg.example.com/owner/demo:1.0` {
		t.Fatalf("镜像地址不符: %q", view.Image)
	}
	if len(view.Unresolved) != 0 {
		t.Fatalf("不应残留占位: %v", view.Unresolved)
	}
}

// TestPreviewStoreChannelImageSelectedChannel 选择渠道 + 用户改参数后地址跟随
func TestPreviewStoreChannelImageSelectedChannel(t *testing.T) {
	svc := &StoreService{}
	view, err := svc.PreviewStoreChannelImage(previewApp(t, previewSpecTOML), `beta`, map[string]string{
		`MIRROR`: `docker.cnb.cool/owner`,
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if view.Channel != `beta` || view.ChannelName != `测试版` {
		t.Fatalf("渠道不符: %q/%q", view.Channel, view.ChannelName)
	}
	if view.Image != `docker.cnb.cool/owner/demo:beta` {
		t.Fatalf("镜像地址不符: %q", view.Image)
	}
}

// TestPreviewStoreChannelImageUnresolved 用户未填的引用参数残留为占位（不报错、不阻断）
func TestPreviewStoreChannelImageUnresolved(t *testing.T) {
	const specTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"

[[options]]
name  = "REG"
type  = "string"
label = "镜像源"

[[channels]]
name    = "stable"
default = true
image   = "${REG}/demo:latest"
`
	svc := &StoreService{}
	view, err := svc.PreviewStoreChannelImage(previewApp(t, specTOML), ``, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if len(view.Unresolved) != 1 || view.Unresolved[0] != `REG` {
		t.Fatalf("应残留未填占位 REG，实际 %v", view.Unresolved)
	}
}
