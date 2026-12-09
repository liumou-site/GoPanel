package service

import (
	"strings"
	"testing"
)

func TestNormalizeAIRequest(t *testing.T) {
	values := map[string]string{
		`ai_0_account_uuid`: ` uuid-1 `, `ai_0_model`: ` model-a `, `PORT`: `8080`,
	}
	cleaned, uuid, model := NormalizeAIRequest(values)
	if strings.Compare(uuid, `uuid-1`) != 0 || strings.Compare(model, `model-a`) != 0 {
		t.Fatalf(`AI 绑定字段拆分有误：uuid=%q model=%q`, uuid, model)
	}
	if _, ok := cleaned[`ai_0_account_uuid`]; ok {
		t.Fatalf(`绑定字段不应留在安装变量表中`)
	}
	if strings.Compare(cleaned[`PORT`], `8080`) != 0 || strings.Compare(values[`ai_0_account_uuid`], ` uuid-1 `) != 0 {
		t.Fatalf(`普通变量与原表单值不应被修改：%+v`, cleaned)
	}
}

func TestNormalizeStoreAI(t *testing.T) {
	if normalizeStoreAI(nil) != nil {
		t.Fatalf(`未声明 [ai] 时应返回 nil`)
	}
	ai := normalizeStoreAI(&appAIRaw{
		Required: true, Env: &appAIEnvRaw{APIKey: ` MY_KEY `, BaseURL: ` MY_URL `},
	})
	if ai == nil || !ai.Required || strings.Compare(ai.Env.APIKey, `MY_KEY`) != 0 || strings.Compare(ai.Env.BaseURL, `MY_URL`) != 0 {
		t.Fatalf(`[ai] 声明规范化有误：%+v`, ai)
	}
}

func TestResolveStoreAISkipsWithoutDeclaration(t *testing.T) {
	result, err := resolveStoreAI(&StoreAppSpec{}, &StoreApplyRequest{AIAccountUuid: `uuid-1`})
	if err != nil || result != nil {
		t.Fatalf(`未声明 [ai] 的应用不应绑定账户：%+v %v`, result, err)
	}
}

func TestResolveStoreAIRequired(t *testing.T) {
	_, err := resolveStoreAI(
		&StoreAppSpec{AI: &StoreAI{Required: true}}, &StoreApplyRequest{},
	)
	if err == nil {
		t.Fatalf(`必选绑定应用未选账户时应报错`)
	}
	result, err := resolveStoreAI(
		&StoreAppSpec{AI: &StoreAI{}}, &StoreApplyRequest{},
	)
	if err != nil || result != nil {
		t.Fatalf(`可选绑定应用未选账户时应跳过：%+v %v`, result, err)
	}
}

func TestStoreAppNeedsAI(t *testing.T) {
	cases := []struct {
		spec *StoreAppSpec
		want bool
	}{
		{&StoreAppSpec{Tags: []string{`ai`}}, true},
		{&StoreAppSpec{Tags: []string{`llm-tools`}}, true},
		{&StoreAppSpec{Ident: `ollama-webui`}, true},
		{&StoreAppSpec{Ident: `dify`}, true},
		{&StoreAppSpec{Name: `Mail Server`, Ident: `mail`}, false},
		{&StoreAppSpec{Ident: `nginx`}, false},
	}
	for _, tc := range cases {
		if got := storeAppNeedsAI(tc.spec); got != tc.want {
			t.Fatalf(`AI 应用识别有误 %+v：got=%v want=%v`, tc.spec, got, tc.want)
		}
	}
}

func TestAIBindingOf(t *testing.T) {
	if uuid, model := aiBindingOf(nil); strings.Compare(uuid, ``) != 0 || strings.Compare(model, ``) != 0 {
		t.Fatalf(`空概要应返回空绑定：%s %s`, uuid, model)
	}
	uuid, model := aiBindingOf(&StorePlanAI{AccountUuid: `u1`, Model: `m1`})
	if strings.Compare(uuid, `u1`) != 0 || strings.Compare(model, `m1`) != 0 {
		t.Fatalf(`绑定概要提取有误：%s %s`, uuid, model)
	}
}
