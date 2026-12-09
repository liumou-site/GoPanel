package dnslink

import (
	"strings"
	"testing"
)

func TestFullDomainOf(t *testing.T) {
	cases := []struct {
		name   string
		host   string
		domain string
		want   string
	}{
		{"根记录", `@`, `example.com`, `example.com`},
		{"空主机记录", ``, `example.com`, `example.com`},
		{"一级子域", `www`, `example.com`, `www.example.com`},
		{"多级子域", `a.b`, `example.com`, `a.b.example.com`},
		{"已含域名后缀", `www.example.com`, `example.com`, `www.example.com`},
		{"等于域名", `example.com`, `example.com`, `example.com`},
		{"域名大小写与尾点归一", `WWW`, `Example.COM.`, `www.example.com`},
		{"主机记录带尾点", `www.`, `example.com`, `www.example.com`},
		{"域名为空", `www`, ``, ``},
		{"重复尾点", `www..`, `example.com..`, `www.example.com`},
	}
	for _, c := range cases {
		if got := FullDomainOf(c.host, c.domain); strings.Compare(got, c.want) != 0 {
			t.Fatalf("%s: FullDomainOf(%q, %q) = %q, want %q", c.name, c.host, c.domain, got, c.want)
		}
	}
}

func TestDomainOf(t *testing.T) {
	cases := []struct {
		name       string
		fullDomain string
		want       string
	}{
		{"一级子域", `www.example.com`, `example.com`},
		{"多级子域只去首段", `a.b.example.com`, `b.example.com`},
		{"根记录", `example.com`, `com`},
		{"大小写与尾点归一", `WWW.Example.COM.`, `example.com`},
		{"空值", ``, ``},
	}
	for _, c := range cases {
		if got := DomainOf(c.fullDomain); strings.Compare(got, c.want) != 0 {
			t.Fatalf("%s: DomainOf(%q) = %q, want %q", c.name, c.fullDomain, got, c.want)
		}
	}
}
