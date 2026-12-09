// store_channel_render_test.go 渠道镜像「多平台分发」相关的渲染用例（ISSUE #90）。
//
// 场景：同一应用在多个 registry 分发镜像，商店用「镜像源」下拉 + 渠道 image
// 引用的方式表达；渠道 image 里引用的变量值本身可能还含 ${...}，面板必须
// 展开干净 —— compose 不对 .env 的值做二次插值。
package service

import (
	"strings"
	"testing"
)

// TestApplyStoreChannelVarsNested 渠道镜像嵌套引用：值里还含 ${} 的变量必须继续展开
// （ISSUE #90：只展开一层会把 ${TAG} 当字面量写进 .env，compose 对 .env 的值
// 不做二次插值，容器最终会拿带占位符的镜像名去拉取）
func TestApplyStoreChannelVarsNested(t *testing.T) {
	const nestedTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"

compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "BASE"
label   = "镜像源"
type    = "string"
default = "reg.example.com/owner"

[[options]]
name    = "TAG"
label   = "标签"
type    = "string"
default = "${BASE}:1.0"

[[channels]]
name    = "stable"
default = true
image   = "${TAG}"
`
	spec, err := ParseStoreApp([]byte(nestedTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	vars, _ := BuildStoreVars(spec, nil, nil)
	ApplyStoreChannelVars(spec, ``, vars)
	if strings.Compare(vars[storeVarChannelImage], `reg.example.com/owner:1.0`) != 0 {
		t.Fatalf("嵌套引用未完全展开: %q", vars[storeVarChannelImage])
	}

	// 用户改镜像源：展开结果跟随
	vars2, _ := BuildStoreVars(spec, map[string]string{`BASE`: `docker.cnb.cool/owner/repo`}, nil)
	ApplyStoreChannelVars(spec, ``, vars2)
	if strings.Compare(vars2[storeVarChannelImage], `docker.cnb.cool/owner/repo:1.0`) != 0 {
		t.Fatalf("切换镜像源后未跟随: %q", vars2[storeVarChannelImage])
	}
}

// TestApplyStoreChannelVarsCycle 变量循环引用：必须在有限轮内停下，不死循环
func TestApplyStoreChannelVarsCycle(t *testing.T) {
	const cycleTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"

compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "A"
label   = "A"
type    = "string"
default = "${B}"

[[options]]
name    = "B"
label   = "B"
type    = "string"
default = "${A}"

[[channels]]
name    = "stable"
default = true
image   = "${A}"
`
	spec, err := ParseStoreApp([]byte(cycleTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	vars, _ := BuildStoreVars(spec, nil, nil)
	ApplyStoreChannelVars(spec, ``, vars)
	// 不校验具体结果，只要求调用能返回（无死循环）
	if strings.Compare(vars[storeVarChannelImage], ``) == 0 {
		t.Fatal("循环引用不应渲染为空串")
	}
}
