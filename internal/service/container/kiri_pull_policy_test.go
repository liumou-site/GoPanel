// kiri_pull_policy_test.go Kiri HTTPS→HTTP 跳转错误解析测试。
package container

import (
	"errors"
	"strings"
	"testing"
)

// TestKiriRedirectHost 从真实 Kiri 报错中只提取 http:// 跳转主机。
func TestKiriRedirectHost(t *testing.T) {
	err := errors.New(`network error: io: https://ccr.ccs.tencentyun.com/v2/ssh-go/backend/blobs/sha256:dbd22a7bbb5a788a76e9d0364a1b293c55461f4544048c793e437a02bd376085 redirects to http://ccr-maz-1253687700.cos.ap-guangzhou.myqcloud.com/docker/registry/v2/blobs/sha256/db/dbd22a7bbb5a788a76e9d0364a1b293c55461f4544048c793e437a02bd376085/data?q-sign-algorithm=sha1: https to http, to a host not listed in insecure-registries`)
	host, ok := kiriRedirectHost(err)
	if !ok || strings.Compare(host, `ccr-maz-1253687700.cos.ap-guangzhou.myqcloud.com`) != 0 {
		t.Fatalf("解析跳转主机 = (%q, %v)", host, ok)
	}
}

// TestKiriRedirectHostIgnoresOtherErrors 非 HTTPS→HTTP 错误不得触发自动放宽。
func TestKiriRedirectHostIgnoresOtherErrors(t *testing.T) {
	for _, msg := range []string{
		`network error: connection refused`,
		`https://registry.example/v2/ redirects to https://cdn.example/data`,
		`https://registry.example/v2/ redirects to http://user:pass@cdn.example/data: https to http`,
	} {
		if host, ok := kiriRedirectHost(errors.New(msg)); ok {
			t.Errorf("%q 不应解析出主机，实际 %q", msg, host)
		}
	}
	if _, ok := kiriRedirectHost(nil); ok {
		t.Error("nil 错误不应解析出主机")
	}
}
