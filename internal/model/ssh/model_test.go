package ssh

import (
	"encoding/json"
	"strings"
	"testing"
)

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
		if got := v.Label(); strings.Compare(got, want) != 0 {
			t.Errorf("RootLogin(%q).Label() = %q，期望 %q", v, got, want)
		}
	}
	for _, v := range []RootLogin{"", "YES", "unknown"} {
		if v.Valid() {
			t.Errorf("RootLogin(%q).Valid() 应为 false", v)
		}
		if got := v.Label(); strings.Compare(got, string(v)) != 0 {
			t.Errorf("未知档位 Label 应回退原值，实际 %q", got)
		}
	}
}

func TestLoginModeValidAndAllowsRoot(t *testing.T) {
	if !LoginModePassword.Valid() || !LoginModeKeyOnly.Valid() {
		t.Fatal("password / key-only 应为合法登录方式")
	}
	if LoginMode("").Valid() || LoginMode("KEY-ONLY").Valid() {
		t.Fatal("空值与大小写不一致的值不应合法")
	}
	if got := LoginModePassword.Label(); strings.Compare(got, "允许密码登录") != 0 {
		t.Fatalf("允许密码登录 Label = %q", got)
	}
	if got := LoginModeKeyOnly.Label(); strings.Compare(got, "仅密钥登录") != 0 {
		t.Fatalf("仅密钥登录 Label = %q", got)
	}

	for _, root := range []RootLogin{RootLoginNo, RootLoginProhibitPassword, RootLoginYes} {
		if !LoginModePassword.AllowsRoot(root) {
			t.Errorf("允许密码模式应允许 root=%s", root)
		}
	}
	for _, root := range []RootLogin{RootLoginNo, RootLoginProhibitPassword} {
		if !LoginModeKeyOnly.AllowsRoot(root) {
			t.Errorf("仅密钥模式应允许 root=%s", root)
		}
	}
	if LoginModeKeyOnly.AllowsRoot(RootLoginYes) {
		t.Fatal("仅密钥模式不应允许 root=yes")
	}
	if LoginModePassword.AllowsRoot(RootLogin("unknown")) {
		t.Fatal("非法 root 档位不应被任何全局方式允许")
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

func TestPrivateKeyInstallPublicKeyDefaultsOn(t *testing.T) {
	var create CreatePrivateKeyRequest
	if err := json.Unmarshal([]byte(`{"name":"id_test","type":"ed25519"}`), &create); err != nil {
		t.Fatal(err)
	}
	if !create.ShouldInstallPublicKey() {
		t.Fatal("创建私钥省略 install_public_key 时应默认写入 authorized_keys")
	}
	var createOff CreatePrivateKeyRequest
	if err := json.Unmarshal([]byte(`{"name":"id_test","install_public_key":false}`), &createOff); err != nil {
		t.Fatal(err)
	}
	if createOff.ShouldInstallPublicKey() {
		t.Fatal("显式传 install_public_key=false 时应跳过 authorized_keys")
	}
	var imported ImportPrivateKeyRequest
	if err := json.Unmarshal([]byte(`{"name":"id_imported","private_key":"x"}`), &imported); err != nil {
		t.Fatal(err)
	}
	if !imported.ShouldInstallPublicKey() {
		t.Fatal("导入私钥省略 install_public_key 时应默认写入 authorized_keys")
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
