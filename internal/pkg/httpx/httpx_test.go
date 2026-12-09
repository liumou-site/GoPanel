// httpx_test.go httpx 包单测：代理地址解析、走/不走代理、热更新与连通性测试。
//
// 不依赖数据库（KV 读取失败时按环境变量回退），用 httptest 假代理验证链路。
package httpx

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseProxyURL(t *testing.T) {
	valid := map[string]string{ // 输入 → 期望协议
		`http://127.0.0.1:7890`:         `http`,
		`https://proxy.example.com`:     `https`,
		`socks5://127.0.0.1:7891`:       `socks5`,
		`socks5h://127.0.0.1:7891`:      `socks5`, // socks5h 归一为 socks5
		`127.0.0.1:7890`:                `http`,   // 缺协议自动补
		`http://user:pass@1.2.3.4:8080`: `http`,   // 带鉴权
		`  http://1.2.3.4:7890  `:       `http`,   // 首尾空白
	}
	for in, want := range valid {
		u, err := ParseProxyURL(in)
		if err != nil {
			t.Errorf("ParseProxyURL(%q) 不应报错: %v", in, err)
			continue
		}
		if strings.Compare(u.Scheme, want) != 0 {
			t.Errorf("ParseProxyURL(%q) scheme = %q, want %q", in, u.Scheme, want)
		}
		if strings.Compare(u.Host, ``) == 0 {
			t.Errorf("ParseProxyURL(%q) 缺主机", in)
		}
	}

	invalid := []string{
		``,
		`   `,
		`ftp://1.2.3.4:21`,         // 协议不支持
		`http://`,                  // 无主机
		`http://1.2.3.4:8080/path`, // 带路径
		"1.2.3.4\n7890",            // 控制字符（首尾空白允许，中间不允许）
		strings.Repeat(`a`, 201),   // 超长
	}
	for _, in := range invalid {
		if _, err := ParseProxyURL(in); err == nil {
			t.Errorf("ParseProxyURL(%q) 应被拒绝", in)
		}
	}
}

// TestTransportProxySwitch 验证共享 Transport 按「配置 → 热更新」切换走代理/直连：
// 假代理收到请求回 via-proxy，直连目标回 direct。
func TestTransportProxySwitch(t *testing.T) {
	hit := false
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		_, _ = w.Write([]byte(`via-proxy`))
	}))
	defer proxySrv.Close()
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`direct`))
	}))
	defer targetSrv.Close()

	// 测试期间 KV 不可用 → 走环境变量回退；结束后恢复原值
	prev := os.Getenv(ProxyEnvName)
	defer func() { _ = os.Setenv(ProxyEnvName, prev) }()
	_ = os.Setenv(ProxyEnvName, ``)

	client := DefaultClient() // 同一个 client 实例贯穿全程，验证热更新

	// ① 环境变量配置代理 → 请求落到假代理
	_ = os.Setenv(ProxyEnvName, proxySrv.URL)
	Invalidate()
	hit = false
	if body := getBody(t, client, targetSrv.URL); strings.Compare(body, `via-proxy`) != 0 {
		t.Fatalf("配置代理后期望经假代理返回 via-proxy, got %q", body)
	}
	if !hit {
		t.Fatal("配置代理后请求未经过假代理")
	}

	// ② 取消配置 → 同一 client 立即恢复直连（热更新）
	_ = os.Setenv(ProxyEnvName, ``)
	Invalidate()
	hit = false
	if body := getBody(t, client, targetSrv.URL); strings.Compare(body, `direct`) != 0 {
		t.Fatalf("取消配置后期望直连返回 direct, got %q", body)
	}
	if hit {
		t.Fatal("取消配置后请求仍经过假代理")
	}
}

// TestProxyTest 验证连通性测试：假代理回 204 视为成功；未配置与非法地址报错。
func TestProxyTest(t *testing.T) {
	prev := os.Getenv(ProxyEnvName)
	defer func() { _ = os.Setenv(ProxyEnvName, prev) }()
	_ = os.Setenv(ProxyEnvName, ``) // 未配置场景不回退环境变量
	Invalidate()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	status, latency, err := ProxyTest(srv.URL, srv.URL, 5*time.Second)
	if err != nil || status != http.StatusNoContent || latency <= 0 {
		t.Fatalf("ProxyTest(假代理) = (%d, %v, %v), 期望 (204, >0, nil)", status, latency, err)
	}
	if _, _, err = ProxyTest(``, ``, time.Second); err == nil {
		t.Fatal("未配置代理地址时应报错")
	}
	if _, _, err = ProxyTest(`ftp://1.2.3.4`, ``, time.Second); err == nil {
		t.Fatal("非法代理协议应报错")
	}
}

// getBody GET 并读取响应体（测试断言用）。
func getBody(t *testing.T, client *http.Client, url string) string {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s 失败: %v", url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s 读取响应失败: %v", url, err)
	}
	return string(data)
}
