package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestRenderStoreTemplateComposeSyntax(t *testing.T) {
	vars := map[string]string{
		`A`:     `a`,
		`EMPTY`: ``,
		`REF`:   `${A}-ref`,
	}
	cases := map[string]string{
		`${A}`:                  `a`,
		`${MISSING:-fallback}`:  `fallback`,
		`${A:-fallback}`:        `a`,
		`${EMPTY:-fallback}`:    `fallback`,
		`${EMPTY-fallback}`:     ``,
		`${MISSING-default}`:    `default`,
		`${MISSING:+alt}`:       ``,
		`${A:+alt}`:             `alt`,
		`${REF}`:                `a-ref`,
		`$$HOME/${A}`:           `$$HOME/a`,
		`${A:-${EMPTY:-inner}}`: `a`,
		`${MISSING:-${A}}`:      `a`,
		`plain`:                 `plain`,
	}
	for input, want := range cases {
		if got := RenderStoreTemplate(input, vars); strings.Compare(got, want) != 0 {
			t.Errorf(`RenderStoreTemplate(%q) = %q，期望 %q`, input, got, want)
		}
	}
	// 循环引用不得死循环，并保留占位提示
	cyclic := map[string]string{`A`: `${B}`, `B`: `${A}`}
	if got := RenderStoreTemplate(`${A}`, cyclic); strings.Compare(got, `${A}`) != 0 {
		t.Errorf(`循环引用应保留占位，实际 %q`, got)
	}
}

func TestStorePreviewVariablesWithDefaults(t *testing.T) {
	vars := map[string]string{
		`MIRROR`: `reg.example.com/owner`,
	}
	unresolved := storeUnresolvedVars(`${MIRROR}/demo:${TAG:-latest}`, vars)
	if len(unresolved) != 0 {
		t.Fatalf("带默认值的 TAG 不应记为未解析: %v", unresolved)
	}
	if got := storeUnresolvedVars(`${REG}/demo:${TAG:-latest}`, map[string]string{}); len(got) != 1 || got[0] != `REG` {
		t.Fatalf("缺少 REG 应只报 REG（TAG 有默认值）: %v", got)
	}
	if got := storeUnresolvedVars(`${REG:-${FALLBACK}}/demo`, map[string]string{}); len(got) != 1 || got[0] != `FALLBACK` {
		t.Fatalf("默认值内缺失变量应报 FALLBACK: %v", got)
	}
	values := storeRelevantVars(`${MIRROR}/demo:${TAG:-latest}`, vars)
	if len(values) != 1 || values[0].Key != `MIRROR` || values[0].Value != `reg.example.com/owner` {
		t.Fatalf("实际使用的变量回显不符: %#v", values)
	}
}

func TestStoreInstalledVarsRoundTripSpecialValues(t *testing.T) {
	raw := strings.Join(formatStoreVars([]StoreVariable{
		{Key: `PASSWORD`, Value: `p@ss$word`},
		{Key: `GREETING`, Value: `hello world`},
		{Key: `PLAIN`, Value: `plain`},
	}), "\n")
	if strings.Compare(raw, "PASSWORD=\"p@ss\\$word\"\nGREETING=\"hello world\"\nPLAIN=plain") != 0 {
		t.Fatalf("快照格式不符: %q", raw)
	}
	got := storeInstalledVarMap(raw)
	if got[`PASSWORD`] != `p@ss$word` || got[`GREETING`] != `hello world` || got[`PLAIN`] != `plain` {
		t.Fatalf("快照还原特殊字符失败: %#v", got)
	}
}

func TestPreviewStoreChannelImageComposeDefaults(t *testing.T) {
	const specTOML = `
schema = "gopanel.store/v1"
ident  = "demo"
name   = "Demo"

[[channels]]
name    = "stable"
default = true
image   = "${MIRROR:-reg.example.com/owner}/demo:${TAG:-1.0}"
`
	svc := &StoreService{}
	view, err := svc.PreviewStoreChannelImage(&storedata.App{Ident: `demo`, Version: `1.0.0`, Spec: specTOML}, ``, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Compare(view.Image, `reg.example.com/owner/demo:1.0`) != 0 {
		t.Fatalf("应使用 compose 默认值渲染镜像，实际 %q", view.Image)
	}
	if len(view.Unresolved) != 0 {
		t.Fatalf("带默认值的变量不应残留未解析: %v", view.Unresolved)
	}
}
