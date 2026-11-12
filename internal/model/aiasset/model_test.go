package aiasset

import "testing"

func TestPlatformApplyDefaults(t *testing.T) {
	m := &Platform{}
	m.ApplyDefaults()
	if m.QuotaAuthType != QuotaAuthBearer || m.APIType != "openai_completions" || m.AuthMode != "bearer" || m.Models != "[]" {
		t.Fatalf("Platform.ApplyDefaults() = %+v", m)
	}

	custom := &Platform{QuotaAuthType: QuotaAuthRaw, APIType: "custom", AuthMode: "header", Models: `["x"]`}
	custom.ApplyDefaults()
	if custom.QuotaAuthType != QuotaAuthRaw || custom.APIType != "custom" || custom.AuthMode != "header" || custom.Models != `["x"]` {
		t.Fatalf("已有值不应被覆盖：%+v", custom)
	}
}

func TestAccountApplyDefaults(t *testing.T) {
	m := &Account{}
	m.ApplyDefaults()
	if m.Enabled != EnabledOn {
		t.Fatalf("Enabled = %q，期望 %q", m.Enabled, EnabledOn)
	}
	off := &Account{Enabled: EnabledOff}
	off.ApplyDefaults()
	if off.Enabled != EnabledOff {
		t.Fatalf("已有的关闭状态被覆盖：%q", off.Enabled)
	}
}

func TestTableNames(t *testing.T) {
	if got := (Platform{}).TableName(); got != "ai_platform" {
		t.Errorf("Platform.TableName = %q", got)
	}
	if got := (Account{}).TableName(); got != "ai_account" {
		t.Errorf("Account.TableName = %q", got)
	}
}
