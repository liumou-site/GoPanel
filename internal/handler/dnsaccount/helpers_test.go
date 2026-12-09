package dnsaccount

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
)

func TestDNSAccountError(t *testing.T) {
	cases := []struct {
		err      error
		contains string
	}{
		{dnsaccountsvc.ErrNotFound, "DNS 账号不存在"},
		{dnsaccountsvc.ErrConflict, "名称已存在"},
		{dnsaccountsvc.ErrCredentialMissing, "缺少 API 凭据"},
		{dnsaccountsvc.ErrInvalidInput, "参数不合法"},
	}
	for _, tc := range cases {
		if got := dnsAccountError(tc.err); strings.Compare(got, "") == 0 || !strings.Contains(got, tc.contains) {
			t.Errorf("dnsAccountError(%v) = %q，期望含 %q", tc.err, got, tc.contains)
		}
		wrapped := fmt.Errorf("ctx: %w", tc.err)
		if got := dnsAccountError(wrapped); !strings.Contains(got, tc.contains) {
			t.Errorf("包装错误应命中映射，实际 %q", got)
		}
	}
	plain := errors.New("网络超时")
	if got := dnsAccountError(plain); strings.Compare(got, plain.Error()) != 0 {
		t.Errorf("未知错误应透传原文，实际 %q", got)
	}
}

func TestAtoi(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  int
	}{
		{"", 0},
		{"?page=4", 4},
		{"?page=abc", 0},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := atoi(c, "page"); got != tc.want {
			t.Errorf("atoi(%q) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}
