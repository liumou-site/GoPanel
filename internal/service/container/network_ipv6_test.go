// network_ipv6_test.go IPv6 能力预检与「改完要不要 IPv6」判定的单测。
package container

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestIPv6Requested 判据是「勾了 IPv6」而非「填了子网」。
//
// ISSUE #118 报错的那条路径恰恰是「勾了 IPv6、没填子网、让 Docker 自动分配」，
// 若按「有没有填子网」来判，正好把最该拦的情况漏掉。
func TestIPv6Requested(t *testing.T) {
	cases := []struct {
		name string
		in   *NetworkCreateInput
		want bool
	}{
		{name: `nil 入参`, in: nil},
		{name: `未勾选`, in: &NetworkCreateInput{Name: `a`}},
		{name: `显式关闭`, in: &NetworkCreateInput{Name: `a`, IPv6: boolPtr(false)}},
		{name: `勾选但未填子网`, in: &NetworkCreateInput{Name: `a`, IPv6: boolPtr(true)}, want: true},
		{name: `勾选并填子网`, in: &NetworkCreateInput{Name: `a`, IPv6: boolPtr(true), IPv6Subnet: `fd00::/64`}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ipv6Requested(tc.in); got != tc.want {
				t.Fatalf("ipv6Requested = %v，期望 %v", got, tc.want)
			}
		})
	}
}

// TestIPv6UpdateRequested 更新要看「改完之后的形态」而不是入参。
//
// 入参没提 IPv6、但网络本是双栈且这次改子网触发重建 —— 重建出来的仍是
// IPv6 网络，一样需要 daemon 开着 ipv6。只看入参会漏判。
func TestIPv6UpdateRequested(t *testing.T) {
	dual := networkDraft{IPv4: true, IPv6: true}
	v4only := networkDraft{IPv4: true}

	if !ipv6UpdateRequested(dual) {
		t.Fatalf("双栈网络改完仍是 IPv6，应判为需要 IPv6")
	}
	if ipv6UpdateRequested(v4only) {
		t.Fatalf("纯 IPv4 网络不需要 IPv6")
	}

	// 关闭 IPv6 的重建不需要 daemon 支持 IPv6
	off := boolPtr(false)
	next := applyNetworkUpdate(dual, &NetworkUpdateInput{IPv6: off})
	if ipv6UpdateRequested(next) {
		t.Fatalf("关掉 IPv6 后重建不需要 daemon 支持 IPv6")
	}
}

// TestCheckIPv6AvailableSkipsWhenNotRequested 不建 IPv6 网络时预检直接放行，
// 连 daemon.json 都不必读（本机没有该文件，读也读不到）。
func TestCheckIPv6AvailableSkipsWhenNotRequested(t *testing.T) {
	svc := &Service{}
	if err := svc.checkIPv6Available(false); err != nil {
		t.Fatalf("未勾选 IPv6 时预检不应拦截: %v", err)
	}
}

// TestCheckIPv6AvailableTolerantWhenConfigUnreadable 读不到 daemon.json 时不拦。
//
// 读不到可能是面板没权限，也可能是 Docker Desktop 这类配置不在文件里的环境；
// 拦下会误伤能用的人。判给引擎，由 classifyNetworkError 兜底翻译。
func TestCheckIPv6AvailableTolerantWhenConfigUnreadable(t *testing.T) {
	if _, err := (&Service{}).GetDaemonConfig(); err == nil {
		t.Skip("本机存在可读的 daemon.json，该用例不适用")
	}
	svc := &Service{}
	if err := svc.checkIPv6Available(true); err != nil {
		t.Fatalf("daemon.json 不可读时不应拦截: %v", err)
	}
}

// TestIPv6AvailabilityError 未开启 IPv6 时给出带码、可执行的错误；
// 已开启时放行。
func TestIPv6AvailabilityError(t *testing.T) {
	if err := ipv6AvailabilityError(true); err != nil {
		t.Fatalf("已开启 IPv6 时应放行: %v", err)
	}
	err := ipv6AvailabilityError(false)
	if err == nil {
		t.Fatal("未开启 IPv6 时应拦截")
	}
	if !errors.Is(err, &berrors.Error{Code: berrors.CodeDockerIPv6Disabled}) {
		t.Fatalf("应带 DOCKER.NETWORK.IPV6_DISABLED 错误码: %v", err)
	}
	for _, want := range []string{`Docker 配置`, `重启 Docker`} {
		if !contains(err.Error(), want) {
			t.Fatalf("文案应包含可执行指引 %q，实际: %s", want, err.Error())
		}
	}
}

// contains 小型包含判定（避免为一行断言引入 strings 依赖到用例头部）。
func contains(text, sub string) bool {
	for i := 0; i+len(sub) <= len(text); i++ {
		if strings.Compare(text[i:i+len(sub)], sub) == 0 {
			return true
		}
	}
	return false
}
