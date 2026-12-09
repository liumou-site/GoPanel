// kiri_security_policy_test.go Kiri 安全策略与自动放行的纯逻辑测试。
package container

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateKiriSecurityPolicy 策略留空回退严格，非法值被拒绝。
func TestValidateKiriSecurityPolicy(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{``, KiriSecurityPolicyStrict},
		{` strict `, KiriSecurityPolicyStrict},
		{`COMPATIBLE`, KiriSecurityPolicyCompatible},
	} {
		got, err := ValidateKiriSecurityPolicy(tc.in)
		if err != nil || strings.Compare(got, tc.want) != 0 {
			t.Errorf("ValidateKiriSecurityPolicy(%q) = (%q, %v)，期望 (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ValidateKiriSecurityPolicy(`loose`); err == nil {
		t.Error("未知策略应被拒绝")
	}
}

// TestKiriAllowInsecureHostAppends 自动追加跳转主机，保留未知字段与已有条目，重复时不重复写。
func TestKiriAllowInsecureHostAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), `.kiri`, `daemon.json`)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(
		`{"log-level":"debug","registry-mirrors":["https://mirror.example"],"insecure-registries":["registry.local:5000"]}`,
	), 0600); err != nil {
		t.Fatal(err)
	}
	host := `ccr-maz-1253687700.cos.ap-guangzhou.myqcloud.com`
	added, cfg, err := kiriAllowInsecureHostAt(path, host)
	if err != nil {
		t.Fatalf("自动放行失败: %v", err)
	}
	if !added || len(cfg.InsecureRegistries) != 2 || strings.Compare(cfg.InsecureRegistries[1], host) != 0 {
		t.Fatalf("未追加上跳转主机: added=%v list=%v", added, cfg.InsecureRegistries)
	}
	added, _, err = kiriAllowInsecureHostAt(path, host)
	if err != nil {
		t.Fatalf("重复放行失败: %v", err)
	}
	if added {
		t.Error("已存在的主机不应重复写入")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("写入不是合法 JSON: %v", err)
	}
	if strings.Compare(string(raw[`log-level`]), `"debug"`) != 0 {
		t.Errorf("未知字段应原样保留，实际 %s", raw[`log-level`])
	}
}

// TestKiriAllowInsecureHostRejectsBadHost 凭据、空格和非法地址不能写进配置。
func TestKiriAllowInsecureHostRejectsBadHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), `.kiri`, `daemon.json`)
	for _, host := range []string{`http://user:pass@mirror.example`, `has space`, `ftp://mirror.example`} {
		if _, _, err := kiriAllowInsecureHostAt(path, host); err == nil {
			t.Errorf("%q 应被拒绝", host)
		}
	}
}
