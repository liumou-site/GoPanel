package aiassistant

import (
	"strings"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func TestChatRequestAutoContextEnabled(t *testing.T) {
	var nilReq *ChatRequest
	if !nilReq.AutoContextEnabled() {
		t.Error("nil 请求应默认开启")
	}
	if !(&ChatRequest{}).AutoContextEnabled() {
		t.Error("未显式传参应默认开启")
	}
	if (&ChatRequest{AutoContext: boolPtr(false)}).AutoContextEnabled() {
		t.Error("显式 false 应关闭")
	}
	if !(&ChatRequest{AutoContext: boolPtr(true)}).AutoContextEnabled() {
		t.Error("显式 true 应开启")
	}
}

func TestToolSettingsClone(t *testing.T) {
	src := ToolSettings{DBQueryEnabled: true, DirectActionEnabled: true}
	cp := src.Clone()
	if cp != src {
		t.Fatalf("Clone() = %+v，期望与源一致 %+v", cp, src)
	}
	cp.DBQueryEnabled = false
	if !src.DBQueryEnabled {
		t.Fatal("拷贝后的修改不应影响源（值类型）")
	}
}

func TestConfigStoreCloneIsDeep(t *testing.T) {
	var nilStore *ConfigStore
	empty := nilStore.Clone()
	if empty == nil || len(empty.Items) != 0 {
		t.Fatalf("nil 源应返回空 store，实际 %+v", empty)
	}

	first := &AiConfig{ID: "a"}
	second := &AiConfig{ID: "b"}
	store := &ConfigStore{ActiveID: "b", Items: []*AiConfig{first, nil, second}}
	clone := store.Clone()
	if clone == store || strings.Compare(clone.ActiveID, "b") != 0 || len(clone.Items) != 2 {
		t.Fatalf("Clone() = %+v", clone)
	}
	clone.Items[0].ID = "changed"
	if strings.Compare(first.ID, "a") != 0 {
		t.Fatal("Clone 必须是深拷贝：修改副本影响了源")
	}
	clone.Items = append(clone.Items, &AiConfig{ID: "c"})
	if len(store.Items) != 3 {
		t.Fatal("追加副本的切片不应影响源切片")
	}
}

func TestConfigStoreFindAndActive(t *testing.T) {
	var nilStore *ConfigStore
	if nilStore.Find("x") != nil || nilStore.Active() != nil {
		t.Fatal("nil store 的 Find/Active 应返回 nil")
	}

	first := &AiConfig{ID: "a"}
	second := &AiConfig{ID: "b"}
	store := &ConfigStore{ActiveID: "b", Items: []*AiConfig{first, nil, second}}
	if got := store.Find("b"); got != second {
		t.Fatalf("Find(b) = %v，期望 second", got)
	}
	if got := store.Find("missing"); got != nil {
		t.Fatalf("Find(missing) = %v，期望 nil", got)
	}
	if got := store.Active(); got != second {
		t.Fatalf("Active() 应返回 ActiveID 对应项，实际 %v", got)
	}

	store.ActiveID = "missing"
	if got := store.Active(); got != first {
		t.Fatalf("ActiveID 找不到时应回退第一项，实际 %v", got)
	}
}
