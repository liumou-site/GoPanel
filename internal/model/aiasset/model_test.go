package aiasset

import (
	"strings"
	"testing"
)

func TestPlatformApplyDefaults(t *testing.T) {
	m := &Platform{}
	m.ApplyDefaults()
	if strings.Compare(m.QuotaAuthType, QuotaAuthBearer) != 0 || strings.Compare(m.APIType, "openai_completions") != 0 || strings.Compare(m.AuthMode, "bearer") != 0 || strings.Compare(m.Models, "[]") != 0 {
		t.Fatalf("Platform.ApplyDefaults() = %+v", m)
	}

	custom := &Platform{QuotaAuthType: QuotaAuthRaw, APIType: "custom", AuthMode: "header", Models: `["x"]`}
	custom.ApplyDefaults()
	if strings.Compare(custom.QuotaAuthType, QuotaAuthRaw) != 0 || strings.Compare(custom.APIType, "custom") != 0 || strings.Compare(custom.AuthMode, "header") != 0 || strings.Compare(custom.Models, `["x"]`) != 0 {
		t.Fatalf("已有值不应被覆盖：%+v", custom)
	}
}

func TestAccountApplyDefaults(t *testing.T) {
	m := &Account{}
	m.ApplyDefaults()
	if strings.Compare(m.Enabled, EnabledOn) != 0 {
		t.Fatalf("Enabled = %q，期望 %q", m.Enabled, EnabledOn)
	}
	off := &Account{Enabled: EnabledOff}
	off.ApplyDefaults()
	if strings.Compare(off.Enabled, EnabledOff) != 0 {
		t.Fatalf("已有的关闭状态被覆盖：%q", off.Enabled)
	}
}

func TestTableNames(t *testing.T) {
	if got := (Platform{}).TableName(); strings.Compare(got, "ai_platform") != 0 {
		t.Errorf("Platform.TableName = %q", got)
	}
	if got := (Account{}).TableName(); strings.Compare(got, "ai_account") != 0 {
		t.Errorf("Account.TableName = %q", got)
	}
}
