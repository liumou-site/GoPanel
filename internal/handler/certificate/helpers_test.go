package certificate

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
)

func TestParseSwitch(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"on", true}, {"ON", true}, {" true ", true}, {"1", true}, {"yes", true},
		{"off", false}, {"false", false}, {"0", false}, {"", false}, {"random", false},
	}
	for _, tc := range cases {
		if got := parseSwitch(tc.in); got != tc.want {
			t.Errorf("parseSwitch(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

func TestSplitDomains(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"a.com,b.com", []string{"a.com", "b.com"}},
		{"a.com; b.com\nc.com\td.com", []string{"a.com", "b.com", "c.com", "d.com"}},
		{" , ; \n ", []string{}},
	}
	for _, tc := range cases {
		if got := splitDomains(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitDomains(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

func TestCertError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{sslsvc.ErrNotFound, "证书不存在，请刷新后重试"},
		{sslsvc.ErrConflict, "证书名称已存在"},
		{sslsvc.ErrInUse, "该证书已被反向代理站点引用，请先解除引用"},
		{sslsvc.ErrInvalidInput, "参数不合法（名称与至少一个域名必填，密钥位数支持 2048/3072/4096）"},
	}
	for _, tc := range cases {
		if got := certError(tc.err); strings.Compare(got, tc.want) != 0 {
			t.Errorf("certError(%v) = %q，期望 %q", tc.err, got, tc.want)
		}
	}
	// errors.Is 包装后仍应命中映射
	wrapped := errors.Join(errors.New("ctx"), sslsvc.ErrNotFound)
	if got := certError(wrapped); strings.Compare(got, "证书不存在，请刷新后重试") != 0 {
		t.Errorf("包装错误应命中映射，实际 %q", got)
	}
	plain := errors.New("原始错误")
	if got := certError(plain); strings.Compare(got, plain.Error()) != 0 {
		t.Errorf("未知错误应透传原文，实际 %q", got)
	}
}
