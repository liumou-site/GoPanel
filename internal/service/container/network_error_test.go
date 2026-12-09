// network_error_test.go 引擎报错分类单测：钉住「哪句话翻译成哪个码」。
//
// 这些关键词是从真实报错里抄来的（ISSUE #118 的 IPv6 地址池耗尽就是第一条），
// 措辞一旦被 Docker 改掉，测试会红 —— 那正是我们需要知道的时候。
package container

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestClassifyNetworkError 逐条校验关键词 → 错误码的映射。
func TestClassifyNetworkError(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want berrors.ErrorCode
	}{
		{
			// ISSUE #118 的原始报错
			name: `IPv6 默认地址池耗尽`,
			raw: `Error response from daemon: could not find an available, non-overlapping ` +
				`IPv6 address pool among the defaults to assign to the network`,
			want: berrors.CodeDockerIPv6PoolExhausted,
		},
		{
			name: `daemon 未开 ipv6`,
			raw:  `Error response from daemon: IPv6 is not enabled on this daemon`,
			want: berrors.CodeDockerIPv6Disabled,
		},
		{
			name: `子网与已有网络重叠`,
			raw:  `Error response from daemon: Pool overlaps with other one on this address space`,
			want: berrors.CodeDockerSubnetOverlap,
		},
		{
			name: `子网字面量非法`,
			raw:  `Error response from daemon: invalid subnet 10.0.0.0/33`,
			want: berrors.CodeDockerSubnetInvalid,
		},
		{
			name: `同名网络已存在`,
			raw:  `Error response from daemon: network with name app-net already exists`,
			want: berrors.CodeDockerNetworkNameConflict,
		},
		{
			name: `网络被容器占用`,
			raw:  `Error response from daemon: network app-net has active endpoints`,
			want: berrors.CodeDockerNetworkInUse,
		},
		{
			name: `网络不存在`,
			raw:  `Error response from daemon: no such network: app-net`,
			want: berrors.CodeDockerNetworkNotFound,
		},
		{
			name: `引擎连不上`,
			raw:  `Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?`,
			want: berrors.CodeDockerDaemonUnavailable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := classifyNetworkError(errors.New(tc.raw))
			if got := berrors.CodeOf(err); strings.Compare(string(got), string(tc.want)) != 0 {
				t.Fatalf("错误码 = %q，期望 %q", got, tc.want)
			}
			if !errors.Is(err, &berrors.Error{Code: tc.want}) {
				t.Fatalf("errors.Is 按错误码判定失败: %v", err)
			}
		})
	}
}

// TestClassifyNetworkErrorPassthrough 未命中的报错必须原样返回。
//
// 兜底纪律：宁可让用户看到一句难懂的引擎原话，也不能把未知错误伪装成
// 已知错误 —— 那会把用户引到错误的自救方向。
func TestClassifyNetworkErrorPassthrough(t *testing.T) {
	raw := errors.New(`Error response from daemon: something brand new broke`)
	if got := classifyNetworkError(raw); got != raw {
		t.Fatalf("未命中规则时应原样返回，实际: %v", got)
	}
	if nil != classifyNetworkError(nil) {
		t.Fatalf("nil 应返回 nil")
	}
}

// TestClassifyNetworkErrorKeepsCause 引擎原话必须留在错误链里，但不进用户提示。
//
// 两条相反的要求同时成立：
//   - 用户提示只给「为什么 + 怎么办」（Error()）—— 引擎那句报错对站长没有
//     可操作性，正是本次要消灭的东西；
//   - 排障要拿到引擎原话（Detail() / Unwrap()）—— 少了它就无从复现。
func TestClassifyNetworkErrorKeepsCause(t *testing.T) {
	raw := `could not find an available, non-overlapping IPv6 address pool`
	cause := errors.New(raw)
	err := classifyNetworkError(cause)

	var coded *berrors.Error
	if !errors.As(err, &coded) {
		t.Fatalf("应能取出带码错误: %v", err)
	}
	if !strings.Contains(coded.Detail(), raw) {
		t.Fatalf("Detail 应含引擎原文: %s", coded.Detail())
	}
	if strings.Contains(coded.Error(), raw) {
		t.Fatalf("用户文案不应夹带引擎原文: %s", coded.Error())
	}
	if !errors.Is(coded, cause) {
		t.Fatalf("Unwrap 应能沿链找到原始原因")
	}
}

// TestClassifyNetworkErrorMessagesAreActionable 用户文案必须「说原因 + 指路」。
//
// 判据是文案里出现具体可执行的动作词。这不是文字洁癖：ISSUE #118 的痛点
// 就是引擎那句报错**没告诉用户下一步去哪**。
func TestClassifyNetworkErrorMessagesAreActionable(t *testing.T) {
	err := classifyNetworkError(errors.New(
		`could not find an available, non-overlapping IPv6 address pool among the defaults`))
	msg := err.Error()
	for _, want := range []string{`IPv6 子网`, `Docker 配置`} {
		if !strings.Contains(msg, want) {
			t.Fatalf("文案应包含可执行指引 %q，实际: %s", want, msg)
		}
	}
}
