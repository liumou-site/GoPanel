package nodeagent

import (
	"strings"
	"testing"
)

func TestVerifyReasonString(t *testing.T) {
	cases := []struct {
		in   VerifyReason
		want string
	}{
		{VerifyOK, "通过"},
		{VerifyNoToken, "请求未携带节点 API Key"},
		{VerifyNotJoined, "本机尚未通过主节点接入审批"},
		{VerifyMismatch, "API Key 无效或与本机节点 ID 不匹配"},
		{VerifyReason(999), "API Key 无效或与本机节点 ID 不匹配"}, // 未知值走兜底
	}
	for _, tc := range cases {
		if got := tc.in.String(); strings.Compare(got, tc.want) != 0 {
			t.Errorf("VerifyReason(%d).String() = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}
