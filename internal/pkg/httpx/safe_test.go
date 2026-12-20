package httpx

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestIsPublicIP(t *testing.T) {
	cases := map[string]bool{
		`8.8.8.8`:         true,
		`1.1.1.1`:         true,
		`2606:4700::1111`: true,
		`127.0.0.1`:       false,
		`10.0.0.1`:        false,
		`172.16.0.1`:      false,
		`192.168.1.1`:     false,
		`169.254.169.254`: false,
		`100.64.0.1`:      false,
		`::1`:             false,
		`fc00::1`:         false,
		`fe80::1`:         false,
		`0.0.0.0`:         false,
	}
	for raw, want := range cases {
		if got := isPublicIP(net.ParseIP(raw)); got != want {
			t.Errorf(`isPublicIP(%s) = %v, want %v`, raw, got, want)
		}
	}
}

func TestValidatePublicURLRejectsInternal(t *testing.T) {
	for _, raw := range []string{
		`http://127.0.0.1:8080/api`,
		`http://localhost:12395/`,
		`http://10.0.0.5/`,
		`http://169.254.169.254/latest/meta-data/`,
		`https://[::1]/`,
		`ftp://example.com/`,
		`http:///nohost`,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		if err := validatePublicURL(context.Background(), u); err == nil {
			t.Errorf(`validatePublicURL(%s) 应拒绝`, raw)
		}
	}
}

func TestSafeClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`ok`))
	}))
	defer srv.Close()
	client := SafeClient(2 * time.Second)
	_, err := client.Get(srv.URL)
	if err == nil || !strings.Contains(err.Error(), `内网`) {
		t.Fatalf(`SafeClient 访问回环地址应被拦截, got %v`, err)
	}
}
