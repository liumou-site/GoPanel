package dnslink

import (
	"strings"
	"testing"
)

func TestMaskKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"short", "*****"},
		{"12345678901", strings.Repeat("*", 11)}, // 不足 12 位整体打码
		{"123456789012", "1234****9012"},
		{"abcdefghijklmnop", "abcd********mnop"},
	}
	for _, tc := range cases {
		if got := maskKey(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("maskKey(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
	// 打码结果不得泄露中间部分，且长度与原串一致
	key := "super-secret-api-key"
	got := maskKey(key)
	if len(got) != len(key) {
		t.Fatalf("打码后长度 = %d，期望 %d", len(got), len(key))
	}
	if strings.Contains(got, "secret") || strings.Contains(got, "api-key") {
		t.Fatalf("打码结果泄露了密钥内容: %q", got)
	}
}

func TestConfiguredAndInfo(t *testing.T) {
	s := &Service{}
	if s.Configured() {
		t.Fatal("空配置应返回未配置")
	}
	if url, configured, masked := s.Info(); strings.Compare(url, "") != 0 || configured || strings.Compare(masked, "") != 0 {
		t.Fatalf("空配置 Info() = (%q,%v,%q)", url, configured, masked)
	}

	s = &Service{baseURL: "https://dns.example.com", apiKey: "abcdefghijkl"}
	if !s.Configured() {
		t.Fatal("地址与密钥齐备应为已配置")
	}
	url, configured, masked := s.Info()
	if strings.Compare(url, "https://dns.example.com") != 0 || !configured {
		t.Fatalf("Info() = (%q,%v,%q)", url, configured, masked)
	}
	if strings.Compare(masked, "abcd****ijkl") != 0 {
		t.Fatalf("Info 的密钥应打码，实际 %q", masked)
	}
	if strings.Contains(masked, "efgh") {
		t.Fatal("Info 泄露了完整密钥")
	}

	onlyURL := &Service{baseURL: "https://dns.example.com"}
	if onlyURL.Configured() {
		t.Fatal("缺密钥不应算已配置")
	}
}
