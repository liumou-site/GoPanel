package firewall

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

func TestIsPermissionError(t *testing.T) {
	for _, err := range []error{firewallsvc.ErrPermission, firewallsvc.ErrReadOnly} {
		if !isPermissionError(err) {
			t.Errorf("isPermissionError(%v) 应为 true", err)
		}
		wrapped := fmt.Errorf("ctx: %w", err)
		if !isPermissionError(wrapped) {
			t.Errorf("包装后的 %v 应仍能识别", err)
		}
	}
	for _, err := range []error{nil, errors.New("other"), firewallsvc.ErrNotAvailable} {
		if isPermissionError(err) {
			t.Errorf("isPermissionError(%v) 应为 false", err)
		}
	}
}

func TestPermissionHintText(t *testing.T) {
	if got := permissionHintText(errors.New("no colon here")); !strings.Contains(got, "CAP_NET_ADMIN") {
		t.Errorf("无冒号时应给通用提示，实际 %q", got)
	}
	if got := permissionHintText(errors.New("ctx: 缺少 CAP_NET_ADMIN")); strings.Compare(got, "缺少 CAP_NET_ADMIN") != 0 {
		t.Errorf("应取冒号后的说明，实际 %q", got)
	}
}

func TestFirewallError(t *testing.T) {
	cases := []struct {
		err      error
		contains string
	}{
		{firewallsvc.ErrNotAvailable, "未检测到可用的防火墙"},
		{firewallsvc.ErrUnsupported, "不支持该操作"},
		{firewallsvc.ErrReadOnly, "权限不足"},
		{firewallsvc.ErrPermission, "权限不足"},
		{firewallsvc.ErrInvalidInput, "参数不合法"},
		{firewallsvc.ErrInvalidRuleID, "规则标识缺失"},
	}
	for _, tc := range cases {
		if got := firewallError(tc.err); !strings.Contains(got, tc.contains) {
			t.Errorf("firewallError(%v) = %q，期望含 %q", tc.err, got, tc.contains)
		}
	}
	// 持久化失败不加「操作失败」前缀，避免误导用户重复添加
	persist := fmt.Errorf("规则已下发，但持久化失败: %w", firewallsvc.ErrPersistFailed)
	if got := firewallError(persist); strings.HasPrefix(got, "防火墙操作失败") {
		t.Errorf("持久化失败不应加操作失败前缀，实际 %q", got)
	}
	plain := errors.New("iptables: bad rule")
	if got := firewallError(plain); !strings.Contains(got, "bad rule") {
		t.Errorf("未知错误应透传原文，实际 %q", got)
	}
}

func TestBoolQueryAndRuleQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, q := range []string{"?flag=true", "?flag=TRUE", "?flag=1", "?flag=yes", "?flag=on"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+q, nil)
		if !boolQuery(c, "flag") {
			t.Errorf("boolQuery(%q) 应为 true", q)
		}
	}
	for _, q := range []string{"", "?flag=0", "?flag=false", "?flag=x"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+q, nil)
		if boolQuery(c, "flag") {
			t.Errorf("boolQuery(%q) 应为 false", q)
		}
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/x?direction=%20in%20&action=allow&keyword=%20ssh%20", nil)
	r := ruleQuery(c)
	if strings.Compare(r.Direction, "in") != 0 || strings.Compare(r.Action, "allow") != 0 || strings.Compare(r.Keyword, "ssh") != 0 {
		t.Fatalf("ruleQuery() = %+v，筛选字段应去空白", r)
	}
}
