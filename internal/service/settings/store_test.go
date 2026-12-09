package settings

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

func TestStoreSettingsDefaults(t *testing.T) {
	ResetStoreSettingsCacheForTest()
	t.Cleanup(ResetStoreSettingsCacheForTest)

	cfg := StoreSettingsGet()
	if cfg == nil {
		t.Fatal("默认配置不应为 nil")
	}
	if cfg.DefaultCreateUpstream {
		t.Error("默认不应创建上游")
	}
	if cfg.DefaultCreateBackendNode {
		t.Error("默认不应创建后端节点")
	}
	if !cfg.DefaultOpenFirewall {
		t.Error("默认应放开防火墙（沿用安装向导历史默认值）")
	}
	if cfg.MaxVersionTags != settingsdata.DefaultStoreMaxVersionTags {
		t.Errorf("默认版本展示数量 = %d, want %d", cfg.MaxVersionTags, settingsdata.DefaultStoreMaxVersionTags)
	}
	if strings.Compare(cfg.HubTagPriority, settingsdata.DefaultStoreHubTagPriority) != 0 {
		t.Errorf("默认 tag 取数优先方式 = %q, want %q", cfg.HubTagPriority, settingsdata.DefaultStoreHubTagPriority)
	}
}

func TestStoreSettingsSaveNormalizes(t *testing.T) {
	ResetStoreSettingsCacheForTest()
	t.Cleanup(ResetStoreSettingsCacheForTest)

	// KV 在单测环境可能不可用，service 仍会刷新内存缓存；这里只验证归一化与热更新
	saved, _ := StoreSettingsSave(&settingsdata.SaveStoreSettingsRequest{
		DefaultCreateUpstream:    true,
		DefaultCreateBackendNode: true,
		DefaultOpenFirewall:      false,
		MaxVersionTags:           99,
		HubTagPriority:           `DIRECT_FIRST`,
	})
	if saved == nil {
		t.Fatal("保存应返回配置视图")
	}
	if !saved.DefaultCreateUpstream || !saved.DefaultCreateBackendNode || saved.DefaultOpenFirewall {
		t.Errorf("布尔配置未生效: %+v", saved)
	}
	if saved.MaxVersionTags != settingsdata.MaxStoreVersionTags {
		t.Errorf("超过上限应收敛到 %d，实际 %d", settingsdata.MaxStoreVersionTags, saved.MaxVersionTags)
	}
	if strings.Compare(saved.HubTagPriority, settingsdata.StoreHubTagPriorityDirectFirst) != 0 {
		t.Errorf("优先方式应归一化为小写，实际 %q", saved.HubTagPriority)
	}

	cached := StoreSettingsGet()
	if cached.MaxVersionTags != saved.MaxVersionTags || cached.DefaultCreateUpstream != saved.DefaultCreateUpstream || cached.DefaultCreateBackendNode != saved.DefaultCreateBackendNode {
		t.Errorf("缓存未热更新: %+v", cached)
	}
	if strings.Compare(cached.HubTagPriority, settingsdata.StoreHubTagPriorityDirectFirst) != 0 {
		t.Errorf("优先方式缓存未热更新: %+v", cached)
	}

	// 非正数回退默认值；未传优先方式回退默认（旧前端 / 旧请求体兼容）
	zero, _ := StoreSettingsSave(&settingsdata.SaveStoreSettingsRequest{MaxVersionTags: 0})
	if zero == nil || zero.MaxVersionTags != settingsdata.DefaultStoreMaxVersionTags {
		t.Errorf("非正数应回退默认 %d，实际 %+v", settingsdata.DefaultStoreMaxVersionTags, zero)
	}
	if strings.Compare(zero.HubTagPriority, settingsdata.DefaultStoreHubTagPriority) != 0 {
		t.Errorf("未传优先方式应回退默认 %q，实际 %q", settingsdata.DefaultStoreHubTagPriority, zero.HubTagPriority)
	}
}
