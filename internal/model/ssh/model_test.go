package ssh

import (
	"encoding/json"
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
