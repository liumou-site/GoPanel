package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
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
	if strings.Compare(view.Channel, `stable`) != 0 || strings.Compare(view.ChannelName, `稳定版`) != 0 {
		t.Fatalf("应回退缺省渠道 stable，实际 %q/%q", view.Channel, view.ChannelName)
	}
	if strings.Compare(view.Image, `reg.example.com/owner/demo:1.0`) != 0 {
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
	if strings.Compare(view.Channel, `beta`) != 0 || strings.Compare(view.ChannelName, `测试版`) != 0 {
		t.Fatalf("渠道不符: %q/%q", view.Channel, view.ChannelName)
	}
	if strings.Compare(view.Image, `docker.cnb.cool/owner/demo:beta`) != 0 {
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
	if len(view.Unresolved) != 1 || strings.Compare(view.Unresolved[0], `REG`) != 0 {
		t.Fatalf("应残留未填占位 REG，实际 %v", view.Unresolved)
	}
}

// TestPreviewStoreChannelImageSelectSource 复现 ISSUE #127：
// 应用把「镜像源」声明为 select（官方源 / CNB 加速源两档），用户改选加速源后，
// 预览接口必须按**用户选中的值**渲染地址，而不是回退到 default。
//
// 面板侧根因在前端：select 参数曾与「自定义」勾选框一起塞进同一个 Form.Item
// （多子元素 → Form.Item 不注入 value/onChange → 表单值不更新、预览不刷新），
// 本用例守住服务端契约：只要请求带上选中的值，地址就必须跟着走。
func TestPreviewStoreChannelImageSelectSource(t *testing.T) {
	const specTOML = `
schema = "gopanel.store/v1"
ident  = "dbx"
name   = "DBX"

compose = """
services:
  dbx:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "DBX_IMAGE"
label   = "镜像源"
type    = "select"
default = "t8y2/dbx"
options = [
  { value = "t8y2/dbx", label = "官方源（Docker Hub）" },
  { value = "docker.cnb.cool/dbxio.com/dbx", label = "国内加速（CNB）" },
]

[[options]]
name    = "DBX_VERSION"
label   = "镜像版本"
type    = "select"
default = "0.6.33"
options = [
  { value = "0.6.33", label = "0.6.33" },
  { value = "latest", label = "latest" },
]

[[channels]]
name    = "stable"
image   = "${DBX_IMAGE}:${DBX_VERSION}"
default = true
`

	app := &storedata.App{Ident: `dbx`, Version: `0.6.33`, Spec: specTOML}
	svc := &StoreService{}

	// 未选镜像源：回退声明默认值（官方源）
	fallback, err := svc.PreviewStoreChannelImage(app, `stable`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(fallback.Image, `t8y2/dbx:0.6.33`) != 0 {
		t.Fatalf("未选镜像源应回退默认官方源，实际 %q", fallback.Image)
	}

	// 用户改选 CNB 加速源：地址必须跟随（ISSUE #127 的核心断言）
	view, err := svc.PreviewStoreChannelImage(app, `stable`, map[string]string{
		`DBX_IMAGE`: `docker.cnb.cool/dbxio.com/dbx`,
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(view.Image, `docker.cnb.cool/dbxio.com/dbx:0.6.33`) != 0 {
		t.Fatalf("改选 CNB 加速源后地址未跟随，实际 %q", view.Image)
	}
	if len(view.Unresolved) != 0 {
		t.Fatalf("不应残留占位: %v", view.Unresolved)
	}
}

// TestPreviewStoreChannelImageValues 预览响应回显「服务端实际收到的」渲染参数，
// 让「参数到底有没有传上来」可自证：前端选了 CNB 却仍渲染默认源时，
// 对比 values 与界面所选即可判定是前端取值链路断了（见 ISSUE #127）。
func TestPreviewStoreChannelImageValues(t *testing.T) {
	const specTOML = `
schema = "gopanel.store/v1"
ident  = "dbx"
name   = "DBX"

[[options]]
name    = "DBX_IMAGE"
label   = "镜像源"
type    = "select"
default = "t8y2/dbx"

[[options]]
name    = "DBX_VERSION"
label   = "镜像版本"
type    = "select"
default = "0.6.33"

[[options]]
name  = "DBX_PASSWORD"
label = "Web 登录密码"
type  = "password"

[[channels]]
name    = "stable"
image   = "${DBX_IMAGE}:${DBX_VERSION}"
default = true
`

	app := &storedata.App{Ident: `dbx`, Version: `0.6.33`, Spec: specTOML}
	svc := &StoreService{}

	// 收到 CNB 取值：回显里必须是 CNB，且不带出模板未引用的密码参数
	view, err := svc.PreviewStoreChannelImage(app, `stable`, map[string]string{
		`DBX_IMAGE`:    `docker.cnb.cool/dbxio.com/dbx`,
		`DBX_VERSION`:  `0.6.33`,
		`DBX_PASSWORD`: `should-not-leak`,
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	got := map[string]string{}
	for _, item := range view.Values {
		got[item.Key] = item.Value
	}
	if strings.Compare(got[`DBX_IMAGE`], `docker.cnb.cool/dbxio.com/dbx`) != 0 {
		t.Fatalf("回显取值应反映服务端实收参数，实际 %+v", view.Values)
	}
	if _, leaked := got[`DBX_PASSWORD`]; leaked {
		t.Fatalf("模板未引用的参数不应回显（敏感参数泄露）: %+v", view.Values)
	}
	if len(view.Values) != 2 {
		t.Fatalf("应只回显参与拼地址的 2 个参数，实际 %+v", view.Values)
	}

	// 前端取值链路断掉（未传值）：回显为声明默认值，一眼可辨
	fallback, err := svc.PreviewStoreChannelImage(app, `stable`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	fb := map[string]string{}
	for _, item := range fallback.Values {
		fb[item.Key] = item.Value
	}
	if strings.Compare(fb[`DBX_IMAGE`], `t8y2/dbx`) != 0 {
		t.Fatalf("未传值时回显应为默认源，实际 %+v", fallback.Values)
	}
}

// TestPreviewStoreChannelImageTag 选定平台版本 tag 时预览地址按 tag 渲染
// （否则第 1 步显示的镜像地址与实际安装拉取的镜像对不上）
func TestPreviewStoreChannelImageTag(t *testing.T) {
	const specTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"
version = "1.0.0"

[[channels]]
name    = "stable"
default = true
image   = "reg.example.com/owner/demo:${STORE_APP_VERSION}"
`
	svc := &StoreService{}
	app := previewApp(t, specTOML)

	registered, err := svc.PreviewStoreChannelImage(app, `stable`, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(registered.Image, `reg.example.com/owner/demo:1.0.0`) != 0 {
		t.Fatalf("未选定 tag 时应按应用注册版本渲染: %s", registered.Image)
	}

	tagged, err := svc.PreviewStoreChannelImageTag(app, `stable`, nil, `v1.9.1`)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(tagged.Image, `reg.example.com/owner/demo:v1.9.1`) != 0 {
		t.Fatalf("选定 tag 后预览地址应随 tag 渲染: %s", tagged.Image)
	}
}
