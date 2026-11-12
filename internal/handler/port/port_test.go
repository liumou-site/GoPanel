package port

import (
	"errors"
	"fmt"
	"strings"
	"testing"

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

func TestFirewallHint(t *testing.T) {
	err := errors.New("缺少 CAP_NET_ADMIN")
	got := firewallHint(err)
	if !strings.Contains(got, "权限不足，无法修改防火墙规则") || !strings.Contains(got, "CAP_NET_ADMIN") {
		t.Fatalf("提示应包含固定文案与原始错误，实际 %q", got)
	}
}
