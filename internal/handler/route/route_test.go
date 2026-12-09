package route

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	routesvc "cnb.cool/liumou178/GoPanel/internal/service/route"
)

func TestIsPermissionError(t *testing.T) {
	for _, err := range []error{routesvc.ErrPermission, routesvc.ErrReadOnly} {
		if !isPermissionError(err) {
			t.Errorf("isPermissionError(%v) 应为 true", err)
		}
		if !isPermissionError(fmt.Errorf("ctx: %w", err)) {
			t.Errorf("包装后的 %v 应仍能识别", err)
		}
	}
	for _, err := range []error{nil, errors.New("other"), routesvc.ErrNotAvailable} {
		if isPermissionError(err) {
			t.Errorf("isPermissionError(%v) 应为 false", err)
		}
	}
}

func TestPermissionHintText(t *testing.T) {
	if got := permissionHintText(errors.New("no colon")); !strings.Contains(got, "CAP_NET_ADMIN") {
		t.Errorf("无冒号应给通用提示，实际 %q", got)
	}
	if got := permissionHintText(errors.New("ctx: 缺少能力")); strings.Compare(got, "缺少能力") != 0 {
		t.Errorf("应取冒号后说明，实际 %q", got)
	}
}

func TestRouteError(t *testing.T) {
	cases := []struct {
		err      error
		contains string
	}{
		{routesvc.ErrNotAvailable, "未检测到 ip 命令"},
		{fmt.Errorf("ctx: %w", routesvc.ErrPermission), "权限不足"},
		{errors.New("Nexthop has invalid gateway"), "路由操作失败"},
	}
	for _, tc := range cases {
		if got := routeError(tc.err); !strings.Contains(got, tc.contains) {
			t.Errorf("routeError(%v) = %q，期望含 %q", tc.err, got, tc.contains)
		}
	}
	// 非法输入应剥掉前缀，只留具体原因
	invalid := fmt.Errorf("%w: %s", routesvc.ErrInvalidInput, "目标地址格式错误")
	if got := routeError(invalid); strings.Contains(got, "路由操作失败") {
		t.Errorf("非法输入不应走通用失败分支，实际 %q", got)
	}
}
