package internalinvoke

import (
	"net/http"
	"strings"
	"testing"
)

func TestMarkAndUIDRoundTrip(t *testing.T) {
	if !Enabled() || strings.Compare(Token(), ``) == 0 {
		t.Fatal("进程内令牌应默认可用")
	}
	req, err := http.NewRequest(http.MethodGet, `http://127.0.0.1/api/dashboard/summary`, nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	Mark(req, `admin`)
	if got := UID(req); strings.Compare(got, `admin`) != 0 {
		t.Fatalf("自调用身份回读异常: %q", got)
	}
}

func TestUIDRejectsForgedToken(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, `http://127.0.0.1/api/x`, nil)
	req.Header.Set(TokenHeader, `forged-token`)
	req.Header.Set(UserHeader, `admin`)
	if got := UID(req); strings.Compare(got, ``) != 0 {
		t.Fatalf("伪造令牌应被拒绝，实际返回 %q", got)
	}
	// 只带用户头不带令牌同样拒绝
	req2, _ := http.NewRequest(http.MethodGet, `http://127.0.0.1/api/x`, nil)
	req2.Header.Set(UserHeader, `admin`)
	if got := UID(req2); strings.Compare(got, ``) != 0 {
		t.Fatalf("缺少令牌应被拒绝，实际返回 %q", got)
	}
}
