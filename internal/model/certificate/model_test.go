package certificate

import (
	"reflect"
	"testing"
)

func TestValidCertSource(t *testing.T) {
	for _, v := range []string{CertSourceInternal, CertSourceManual, CertSourceACME} {
		if !ValidCertSource(v) {
			t.Errorf("ValidCertSource(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"", "INTERNAL", "manual ", "unknown"} {
		if ValidCertSource(v) {
			t.Errorf("ValidCertSource(%q) 应为 false", v)
		}
	}
}

func TestNormalizeDomains(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Example.COM, WWW.Example.com", "example.com,www.example.com"},
		{"example.com;example.com\nexample.com", "example.com"},
		{"  a.com \t b.com ", "a.com,b.com"},
		{"", ""},
		{" , ; \n ", ""},
	}
	for _, tc := range cases {
		if got := NormalizeDomains(tc.in); got != tc.want {
			t.Errorf("NormalizeDomains(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDomainList(t *testing.T) {
	cases := []struct {
		domains string
		want    []string
	}{
		{"", []string{}},
		{"   ", []string{}},
		{"a.com, b.com ,,c.com", []string{"a.com", "b.com", "c.com"}},
	}
	for _, tc := range cases {
		m := &Certificate{Domains: tc.domains}
		if got := m.DomainList(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("DomainList(%q) = %v，期望 %v", tc.domains, got, tc.want)
		}
	}
}

func TestMatchesDomain(t *testing.T) {
	m := &Certificate{Domains: "example.com, *.b.com"}
	cases := []struct {
		domain string
		want   bool
	}{
		{"", true},
		{"example.com", true},
		{"EXAMPLE.COM", true},
		{"other.com", false},
		{"a.b.com", true},    // 一级子域匹配通配
		{"x.a.b.com", false}, // 多级子域不应匹配（点数不等）
		{"b.com", false},
	}
	for _, tc := range cases {
		if got := m.MatchesDomain(tc.domain); got != tc.want {
			t.Errorf("MatchesDomain(%q) = %v，期望 %v", tc.domain, got, tc.want)
		}
	}
}

func TestCertificateApplyDefaults(t *testing.T) {
	m := &Certificate{Name: "  my cert  ", Domains: "A.com;A.com B.com", Source: " ACME "}
	m.ApplyDefaults()
	if m.Name != "my cert" || m.Source != CertSourceACME {
		t.Fatalf("Name/Source = %q/%q", m.Name, m.Source)
	}
	if m.AutoRenew != "on" || m.KeyType != "2048" {
		t.Fatalf("AutoRenew/KeyType = %q/%q，期望 on/2048", m.AutoRenew, m.KeyType)
	}
	if m.CA != LetsEncrypt {
		t.Fatalf("ACME 来源且 CA 为空应回落 LetsEncrypt，实际 %q", m.CA)
	}
	if m.Domains != "a.com,b.com" {
		t.Fatalf("Domains 归一化 = %q，期望 a.com,b.com", m.Domains)
	}

	internal := &Certificate{Source: ""}
	internal.ApplyDefaults()
	if internal.Source != CertSourceInternal || internal.CA != "" {
		t.Fatalf("internal 来源不应自动填 CA：%+v", internal)
	}
}

func TestCertificateTableName(t *testing.T) {
	if got := (Certificate{}).TableName(); got != "ssl_certificate" {
		t.Fatalf("TableName = %q", got)
	}
}
