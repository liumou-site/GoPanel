package app

import (
	"bytes"
	"strings"
	"testing"
)

// 安装完成后的访问地址：逐条列出完整 URL（网卡 IP + 监听端口），
// 不再打印 http://<本机IP>:12395 这种要用户自己替换的占位符。
func TestPrintAccessURLsFromInterfaces(t *testing.T) {
	t.Setenv(envBaseURL, "")
	t.Setenv("GOPANEL_SERVER_PORT", "18080")
	// 固定配置来源：避免读到宿主机真实 /etc/gopanel/config.toml（开了 TLS 时
	// 协议头变 https，测试会随环境漂移）
	t.Setenv("GOPANEL_CONFIG", t.TempDir()+"/missing.toml")
	var buf bytes.Buffer
	printAccessURLs(&buf)
	out := buf.String()
	if strings.Contains(out, "<本机IP>") {
		t.Fatalf("不应再出现 <本机IP> 占位符: %s", out)
	}
	// 默认 HTTPS 与用户自配 HTTP 都允许，只断言完整回环地址与端口存在
	if !strings.Contains(out, "127.0.0.1:18080") {
		t.Fatalf("应包含回环地址（完整 URL）: %s", out)
	}
	if strings.Count(out, "访问面板") != 1 {
		t.Fatalf("「访问面板」标题只应出现一次: %s", out)
	}
}

// 显式站点地址（域名 / 反代部署）只打印该地址：网卡 IP 在该场景一律不通
func TestPrintAccessURLsExplicitSite(t *testing.T) {
	t.Setenv(envBaseURL, "https://panel.example.com")
	var buf bytes.Buffer
	printAccessURLs(&buf)
	out := buf.String()
	if !strings.Contains(out, "https://panel.example.com") {
		t.Fatalf("应打印显式站点地址: %s", out)
	}
	if strings.Contains(out, "127.0.0.1") {
		t.Fatalf("显式站点地址下不应再列网卡 / 回环地址: %s", out)
	}
}

// 配置读不到（首次安装前 / 配置文件损坏）时按默认端口拼，不 panic 也不空输出
func TestAccessPortFallback(t *testing.T) {
	t.Setenv("GOPANEL_SERVER_PORT", "")
	t.Setenv("GOPANEL_CONFIG", t.TempDir()+"/missing.toml")
	if got := accessPort(); got <= 0 || got > 65535 {
		t.Fatalf("端口兜底非法: %d", got)
	}
}
