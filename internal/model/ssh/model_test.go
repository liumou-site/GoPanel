package ssh

import "testing"

func TestRootLoginValidAndLabel(t *testing.T) {
	labels := map[RootLogin]string{
		RootLoginNo:               "禁止 root 登录",
		RootLoginProhibitPassword: "仅允许密钥登录 root",
		RootLoginYes:              "允许 root 密码登录",
	}
	for v, want := range labels {
		if !v.Valid() {
			t.Errorf("RootLogin(%q).Valid() 应为 true", v)
		}
		if got := v.Label(); got != want {
			t.Errorf("RootLogin(%q).Label() = %q，期望 %q", v, got, want)
		}
	}
	for _, v := range []RootLogin{"", "YES", "unknown"} {
		if v.Valid() {
			t.Errorf("RootLogin(%q).Valid() 应为 false", v)
		}
		if got := v.Label(); got != string(v) {
			t.Errorf("未知档位 Label 应回退原值，实际 %q", got)
		}
	}
}

func TestKeyTypeValid(t *testing.T) {
	for _, v := range []KeyType{KeyTypeEd25519, KeyTypeRSA, KeyTypeECDSA} {
		if !v.Valid() {
			t.Errorf("KeyType(%q).Valid() 应为 true", v)
		}
	}
	for _, v := range []KeyType{"", "ED25519", "dsa"} {
		if v.Valid() {
			t.Errorf("KeyType(%q).Valid() 应为 false", v)
		}
	}
}

func TestWhitelistModeValid(t *testing.T) {
	for _, v := range []WhitelistMode{WhitelistModeAllow, WhitelistModeDeny, WhitelistModeOff} {
		if !v.Valid() {
			t.Errorf("WhitelistMode(%q).Valid() 应为 true", v)
		}
	}
	for _, v := range []WhitelistMode{"", "ALLOW", "block"} {
		if v.Valid() {
			t.Errorf("WhitelistMode(%q).Valid() 应为 false", v)
		}
	}
}
