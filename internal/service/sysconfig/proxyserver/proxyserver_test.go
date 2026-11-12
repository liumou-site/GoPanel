package proxyserver

import (
	"testing"

	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
)

func TestSupportedServer(t *testing.T) {
	for _, name := range servers {
		if !supportedServer(name) {
			t.Errorf("supportedServer(%q) 应为 true（来自清单）", name)
		}
	}
	for _, name := range []string{"", "nginx ", "NGINX", "apache", "unknown"} {
		if supportedServer(name) {
			t.Errorf("supportedServer(%q) 应为 false（严格匹配）", name)
		}
	}
}

func TestServerRunning(t *testing.T) {
	running := proxyserverdata.ServerStatus{Installed: true, Running: true}
	notRunning := proxyserverdata.ServerStatus{Installed: true, Running: false}
	notInstalled := proxyserverdata.ServerStatus{Installed: false, Running: true}

	status := proxyserverdata.Status{Nginx: running, OpenResty: notRunning, Caddy: notInstalled}
	if !serverRunning(status, ServerNginx) {
		t.Error("nginx 已安装且运行中应为 true")
	}
	if serverRunning(status, ServerOpenResty) {
		t.Error("openresty 未运行应为 false")
	}
	if serverRunning(status, ServerCaddy) {
		t.Error("caddy 未安装应为 false")
	}
	if serverRunning(status, "unknown") {
		t.Error("未知服务类型应为 false")
	}
}
