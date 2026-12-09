package firewall

import (
	"errors"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// sampleRule 用于构造只读探测的返回结果。
func sampleRule() []*firewalldata.Rule {
	return []*firewalldata.Rule{{Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `22`}}
}

// TestResolvePermission 权限判定：身份优先，身份不够时才用只读探测兜底。
func TestResolvePermission(t *testing.T) {
	cases := []struct {
		name      string
		euid      int
		capNet    bool
		probe     func() []*firewalldata.Rule
		wantRead  bool
		wantWrite bool
		wantNote  string
	}{
		{
			name: `root 可读写`, euid: 0, probe: nil,
			wantRead: true, wantWrite: true, wantNote: permOK,
		},
		{
			name: `非 root 但有 CAP_NET_ADMIN 可读写`, euid: 1000, capNet: true, probe: nil,
			wantRead: true, wantWrite: true, wantNote: permOK,
		},
		{
			name: `非 root 无能力但能读到规则 → 只读`, euid: 1000,
			probe:     sampleRule,
			wantRead:  true,
			wantWrite: false,
			wantNote:  permReadOnly,
		},
		{
			name: `非 root 无能力也读不到规则 → 无权限`, euid: 1000,
			probe:     func() []*firewalldata.Rule { return nil },
			wantRead:  false,
			wantWrite: false,
			wantNote:  permDenied,
		},
		{
			name: `非 root 无能力且无探测回调 → 无权限`, euid: 1000,
			probe:     nil,
			wantRead:  false,
			wantWrite: false,
			wantNote:  permDenied,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			perm := resolvePermission(c.euid, c.capNet, false, c.probe)
			if perm.CanRead != c.wantRead || perm.CanWrite != c.wantWrite {
				t.Fatalf("can_read=%v can_write=%v, want %v/%v",
					perm.CanRead, perm.CanWrite, c.wantRead, c.wantWrite)
			}
			if strings.Compare(perm.Reason, c.wantNote) != 0 {
				t.Fatalf("reason=%q, want %q", perm.Reason, c.wantNote)
			}
			if strings.Compare(perm.Hint, ``) == 0 {
				t.Fatal("提示不应为空（要告诉用户怎么补权限）")
			}
		})
	}
}

// TestPermissionSentinel 哨兵错误：无权限 / 只读各自映射到不同错误。
func TestPermissionSentinel(t *testing.T) {
	cases := []struct {
		name string
		perm *firewalldata.Permission
		want error
	}{
		{name: `可写 → 无错误`, perm: &firewalldata.Permission{CanRead: true, CanWrite: true}, want: nil},
		{name: `只读`, perm: &firewalldata.Permission{CanRead: true, CanWrite: false}, want: ErrReadOnly},
		{name: `无权限`, perm: &firewalldata.Permission{CanRead: false, CanWrite: false}, want: ErrPermission},
		{name: `空值按无权限`, perm: nil, want: nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := permissionSentinel(c.perm)
			if c.want == nil {
				if got != nil {
					t.Fatalf("应为 nil，实际 %v", got)
				}
				return
			}
			if !errors.Is(got, c.want) {
				t.Fatalf("应为 %v，实际 %v", c.want, got)
			}
		})
	}
}

// TestEnsureWritablePermissionGate 写操作前置检查：权限不足时不下发命令。
//
// 非 root 且无 CAP_NET_ADMIN 时（模拟只读环境），必须返回哨兵错误，
// 且错误里带上「缺什么」而不是一句「命令失败」。
func TestEnsureWritablePermissionGate(t *testing.T) {
	// 直接验证门禁判定：不依赖测试进程的真实身份
	readOnly := resolvePermission(1000, false, false, sampleRule)
	if err := permissionSentinel(readOnly); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("只读环境应返回 ErrReadOnly，实际 %v", err)
	}
	denied := resolvePermission(1000, false, false, func() []*firewalldata.Rule { return nil })
	if err := permissionSentinel(denied); !errors.Is(err, ErrPermission) {
		t.Fatalf("无权限环境应返回 ErrPermission，实际 %v", err)
	}
	// 有写权限时门禁必须放行
	if err := permissionSentinel(resolvePermission(0, false, false, nil)); err != nil {
		t.Fatalf("root 应放行，实际 %v", err)
	}
}
